package Cleaner

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"Dusting/Window/Util"
)

// ScanResiduals 扫描"已卸载但仍残留"的目录：
// 在 %APPDATA% / %LOCALAPPDATA% / %PROGRAMDATA% 下的子目录，如果其名
// 不在已安装程序名集合里且不是系统/浏览器知名目录，则视为残留候选。
//
// 匹配机制说明：注册表里的程序"显示名"多为中文且带版本号（如"腾讯 QQ 9.1.7"），
// 而残留目录名通常是英文品牌（如"Tencent"），直接子串匹配几乎必然失败。
// 因此这里改为：对已安装程序名做"关键词提取"（去版本号 + 拆分 token），
// 再叠加内置品牌名表，目录名按"完整名 / token / 双向子串"三层匹配。
func ScanResiduals(pf ProgressFunc) []ScanItem {
	if pf != nil {
		pf(0, "读取已安装程序（用于排除）…")
	}
	known := buildKnownNames()
	if pf != nil {
		pf(0.2, "已安装程序清单已加载")
	}
	roots := []struct {
		Env, Tag string
	}{
		{"LOCALAPPDATA", "res-loc"},
		{"APPDATA", "res-roa"},
		{"PROGRAMDATA", "res-prog"},
	}

	var out []ScanItem
	for ri, r := range roots {
		base := os.Getenv(r.Env)
		if base == "" {
			continue
		}
		if pf != nil {
			pf(0.2+float32(ri)/float32(len(roots))*0.8, "扫描根目录: "+r.Env)
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if isSystemDir(name) {
				continue
			}
			if isKnownName(name, known) {
				continue
			}
			dir := filepath.Join(base, name)
			items, _ := os.ReadDir(dir)
			if len(items) == 0 {
				// 空目录也提示一下
				out = append(out, ScanItem{
					ID:       r.Tag + "-empty-" + sanitize(name),
					Category: "残留",
					Name:     name + " （空目录）",
					Path:     dir,
					Size:     0,
					Selected: true, // 默认勾选
					IsDir:    true,
					Note:     "未匹配已安装程序",
				})
				continue
			}
			out = append(out, ScanItem{
				ID:       r.Tag + "-" + sanitize(name),
				Category: "残留",
				Name:     name,
				Path:     dir,
				Size:     Util.DirSize(dir),
				Selected: true, // 默认勾选
				IsDir:    true,
				Note:     "未匹配已安装程序，请确认后再清理",
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	if pf != nil {
		pf(1, "程序残留扫描完成")
	}
	return out
}

// residualVersionRe 匹配名称末尾的版本号（如 "9.1.7"、"2024"、"v3.5"、"17"）。
var residualVersionRe = regexp.MustCompile(`(?i)\s*\([^)]*\)\s*$|[vV]?\d+(\.\d+)*(-\w+)?\s*$`)

// buildKnownNames 收集所有"已知应用"关键词集合，来源：
//  1. 已安装程序的 DisplayName / Publisher（去版本号 + token 拆分）
//  2. 内置品牌名表 residualBuiltin（覆盖中英文品牌、厂商、常用工具）
func buildKnownNames() map[string]bool {
	list, _ := ScanInstalled(nil)
	known := make(map[string]bool, len(list)*6+len(residualBuiltin))
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		low := strings.ToLower(s)
		known[low] = true
		for _, t := range tokensOf(low) {
			known[t] = true
		}
		// 去版本号后的"核心名"也加入（如 "qq 9.1.7" → "qq"）
		core := strings.TrimSpace(residualVersionRe.ReplaceAllString(low, ""))
		if core != "" && core != low {
			known[core] = true
			for _, t := range tokensOf(core) {
				known[t] = true
			}
		}
	}
	for _, e := range list {
		add(e.Name)
		add(e.Publisher)
	}
	for _, b := range residualBuiltin {
		known[b] = true
	}
	return known
}

// tokensOf 把名称拆成有意义的英文关键词：
// 先按分隔符（空格/点/下划线/连字符/括号等）切分，再对每个片段做驼峰拆词
// （如 "QQMusic" → ["qq","music"]、"GoogleChrome" → ["google","chrome"]）。
// 中文等非 ASCII 字符作为边界处理（AppData 目录名几乎都是英文/数字）。
func tokensOf(s string) []string {
	repl := strings.NewReplacer(
		",", " ", ".", " ", "_", " ", "-", " ", "/", " ", "\\", " ",
		"(", " ", ")", " ", "[", " ", "]", " ", "+", " ", "@", " ", "#", " ",
	)
	s = repl.Replace(s)
	var out []string
	for _, f := range strings.Fields(s) {
		for _, w := range splitCamel(f) {
			w = strings.ToLower(w)
			if len(w) >= 2 {
				out = append(out, w)
			}
		}
	}
	return out
}

// splitCamel 把一段连续字母数字按驼峰/缩写边界拆成单词：
//   - "GoogleChrome" → ["Google", "Chrome"]（小写转大写边界）
//   - "QQMusic"     → ["QQ", "Music"]（连续大写缩写后接小写）
//   - "Tencent"     → ["Tencent"]
func splitCamel(s string) []string {
	var words []string
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		j := i + 1
		if isUpperRune(runes[i]) {
			// 大写开头：先吞连续大写块
			for j < len(runes) && isUpperRune(runes[j]) {
				j++
			}
			// 块后紧跟小写且块长 > 1：最后那个大写归下一词（"QQ"+"Music"）
			if j < len(runes) && isLowerRune(runes[j]) && j-i > 1 {
				j--
			}
			for j < len(runes) && isLowerRune(runes[j]) {
				j++
			}
		} else {
			// 小写/数字开头：吞到遇大写为止
			for j < len(runes) && !isUpperRune(runes[j]) {
				j++
			}
		}
		if j <= i {
			j = i + 1
		}
		words = append(words, string(runes[i:j]))
		i = j
	}
	return words
}

func isUpperRune(r rune) bool { return r >= 'A' && r <= 'Z' }
func isLowerRune(r rune) bool { return r >= 'a' && r <= 'z' }

// isKnownName 判断目录名是否对应"已知（仍在使用）"的应用：
//  1. 目录名完整匹配 known
//  2. 目录名拆出的 token 命中 known
//  3. 双向子串匹配（目录名与 known 词均要求长度 >= 3，避免单/双字符误伤）
func isKnownName(dirName string, known map[string]bool) bool {
	low := strings.ToLower(strings.TrimSpace(dirName))
	if low == "" {
		return false
	}
	if known[low] {
		return true
	}
	for _, t := range tokensOf(low) {
		if known[t] {
			return true
		}
	}
	if len(low) < 3 {
		return false
	}
	for k := range known {
		if len(k) < 3 {
			continue
		}
		if strings.Contains(low, k) || strings.Contains(k, low) {
			return true
		}
	}
	return false
}

func isSystemDir(name string) bool {
	low := strings.ToLower(name)
	switch low {
	case "microsoft", "windows", "packages", "temp", "tmp",
		"google", "mozilla", "programs", "start menu", "desktop",
		"documents", "downloads", "music", "pictures", "videos", "favorites":
		return true
	}
	return false
}

// residualBuiltin 内置"已知应用"关键词表（小写）。
// 覆盖常见中英文品牌、浏览器/输入法、开发工具、影音工具、社交通讯、
// 游戏平台、远程工具、硬件厂商驱动目录等，避免把仍在使用中的软件数据目录
// 误判为"已卸载残留"。可与已安装程序关键词叠加使用。
var residualBuiltin = []string{
	// 互联网厂商
	"tencent", "qq", "wechat", "weixin", "tim", "wecom", "wxwork",
	"qqmusic", "qqlive", "qqvideo", "tencentvideo", "qqinput", "qqbrowser",
	"alibaba", "ali", "taobao", "tmall", "alipay", "dingtalk", "alicloud", "aliyun",
	"baidu", "baidunetdisk", "baiduinput", "baidubrowser", "baidumap",
	"netease", "163", "cloudmusic", "wangyiyun", "yy", "huya", "douyu",
	"douyin", "kuaishou", "bilibili", "iqiyi", "youku", "mgtv", "acfun",
	"feishu", "lark", "wemeet", "xunlei", "thunder", "weiyun",
	// 浏览器 / 输入法
	"chrome", "google", "googlechrome", "edge", "microsoftedge", "microsoft",
	"mozilla", "firefox", "opera", "brave", "sogou", "sogouinput", "uc", "ucbrowser",
	"360", "360se", "360chrome", "wetype", "sougoupinyin", "baiduinput",
	// 办公 / 设计
	"wps", "kingsoft", "office", "onenote", "outlook", "powerpoint", "excel", "word",
	"adobe", "photoshop", "illustrator", "premiere", "aftereffects", "lightroom", "acrobat", "indesign", "xmind",
	"autodesk", "solidworks", "sketchup", "blender", "unity", "unreal", "godot",
	// 开发工具
	"jetbrains", "intellij", "pycharm", "goland", "webstorm", "clion", "datagrip", "rider", "phpstorm", "rubymine",
	"visualstudio", "vscode", "visualstudiocode", "sublime", "notepadplusplus", "atom",
	"nodejs", "node", "npm", "yarn", "pnpm", "python", "anaconda", "miniconda", "java", "jdk", "oracle",
	"git", "github", "githubdesktop", "gitlab", "docker", "kubernetes", "mysql", "postgresql", "mongodb", "redis",
	"wireshark", "postman", "insomnia", "fiddler", "charles", "xshell", "xftp", "putty", "securecrt",
	"cmake", "mingw", "msys2", "cygwin", "wsl", "flutter", "dart", "android", "androidstudio", "gradle", "maven",
	// 影音 / 工具
	"potplayer", "vlc", "kmplayer", "mpc", "gplayer", "kodi", "plex", "foobar2000", "kugou", "kuwo", "migu",
	"spotify", "itunes", "apple", "kindle", "calibre", "everything", "listary", "totalcmd", "totalcommander",
	"7zip", "7-zip", "winrar", "bandizip", "winzip", "peazip", "irfanview", "honeyview", "xnview",
	// 社交 / 通讯
	"discord", "telegram", "telegramdesktop", "slack", "zoom", "teams", "skype", "whatsapp", "signal", "line", "kakaotalk",
	"facebook", "messenger", "twitter", "instagram", "linkedin", "reddit",
	// 游戏平台
	"steam", "epic", "epicgames", "battlenet", "gog", "origin", "uplay", "ubisoft", "riot", "lol", "leagueoflegends", "valorant",
	"minecraft", "wegame", "xbox", "playstation", "nintendo",
	// 远程 / 系统
	"sunlogin", "sunloginclient", "todesk", "rustdesk", "teamviewer", "anydesk", "parsec", "radmin", "vnc", "realvnc",
	"vmware", "virtualbox", "parallels", "dockerdesktop",
	// 硬件厂商驱动目录
	"intel", "nvidia", "amd", "ati", "corsair", "logitech", "razer", "asustek", "asus", "msi", "gigabyte", "qualcomm",
	"realtek", "synaptics", "elantech", "samsung", "huawei", "xiaomi", "lenovo", "dell", "hp", "acer", "seagate",
	"western", "sandisk", "steelseries", "hyperx", "roccat", "coolermaster", "thermaltake", "evga",
	// 其他常见
	"electron", "dotnet", "directx", "gamebar", "powershell", "terminal",
	"1password", "lastpass", "authy", "obs", "obsproject", "bandicam", "npcap", "winpcap", "vcredist", "visualc",
}
