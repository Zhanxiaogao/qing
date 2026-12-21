// Package appver 提供应用版本号真相源、开源仓库常量及语义化版本比对。
package appver

import (
	"strconv"
	"strings"
)

const (
	// RepoOwner 是开源仓库所有者。
	RepoOwner = "qover12"
	// RepoName 是开源仓库名称。
	RepoName = "qing"
	// License 是项目开源协议名称。
	License = "MIT License"
	// MetaBranch 是承载静态更新清单 latest.json 的独立分支名。
	MetaBranch = "release-meta"
	// MetaFileName 是静态更新清单文件名。
	MetaFileName = "latest.json"

	githubScheme   = "https://"
	githubHost     = "github.com"
	githubAPIHost  = "api.github.com"
	githubRawHost  = "raw.githubusercontent.com"
	pagesHost      = RepoOwner + ".github.io"
	jsdelivrFastly = "fastly.jsdelivr.net"
	jsdelivrCDN    = "cdn.jsdelivr.net"
	cnbHost        = "cnb.cool"
	mirrorHost1    = "ghfast.top"
	mirrorHost2    = "gh-proxy.com"
	mirrorHost3    = "ghproxy.net"
)

// Version 为编译期通过 -ldflags "-X qing/core/internal/appver.Version=vX.Y.Z" 注入的版本号。
// 未注入（例如本地裸 go build）时默认回退为 "dev"。
var Version = "dev"

// RepoURL 返回 GitHub 项目主页地址。
func RepoURL() string {
	return githubScheme + githubHost + "/" + RepoOwner + "/" + RepoName
}

// ReleasesURL 返回 GitHub Releases 页面地址。
func ReleasesURL() string {
	return RepoURL() + "/releases"
}

// IssuesNewURL 返回 GitHub 问题反馈模板选择页地址。
func IssuesNewURL() string {
	return RepoURL() + "/issues/new/choose"
}

// LatestReleaseAPIURL 返回 GitHub 最新正式 Release 查询接口地址。
func LatestReleaseAPIURL() string {
	return githubScheme + githubAPIHost + "/repos/" + RepoOwner + "/" + RepoName + "/releases/latest"
}

// FastlyJsDelivrManifestURL 返回 fastly.jsdelivr.net 节点上的静态更新清单地址。
func FastlyJsDelivrManifestURL() string {
	return githubScheme + jsdelivrFastly + "/gh/" + RepoOwner + "/" + RepoName + "@" + MetaBranch + "/" + MetaFileName
}

// CDNJsDelivrManifestURL 返回 cdn.jsdelivr.net 节点上的静态更新清单地址。
func CDNJsDelivrManifestURL() string {
	return githubScheme + jsdelivrCDN + "/gh/" + RepoOwner + "/" + RepoName + "@" + MetaBranch + "/" + MetaFileName
}

// CNBManifestURL 返回 CNB.cool 镜像仓库上的静态更新清单地址。
func CNBManifestURL() string {
	return githubScheme + cnbHost + "/" + RepoOwner + "/" + RepoName + "/-/git/raw/" + MetaBranch + "/" + MetaFileName
}

// PagesManifestURL 返回 GitHub Pages 托管的静态更新清单地址。
func PagesManifestURL() string {
	return githubScheme + pagesHost + "/" + RepoName + "/" + MetaFileName
}

// GitHubRawManifestURL 返回 GitHub Raw 上的静态更新清单地址。
func GitHubRawManifestURL() string {
	return githubScheme + githubRawHost + "/" + RepoOwner + "/" + RepoName + "/" + MetaBranch + "/" + MetaFileName
}

// DefaultMirrors 返回客户端内置的公益反代前缀兜底列表（优先采用 latest.json 下发的动态列表）。
func DefaultMirrors() []string {
	return []string{
		githubScheme + mirrorHost1 + "/",
		githubScheme + mirrorHost2 + "/",
		githubScheme + mirrorHost3 + "/",
	}
}

// Current 返回规范化后的当前版本号（去首尾空白；为空时回退 "dev"）。
func Current() string {
	v := strings.TrimSpace(Version)
	if v == "" {
		return "dev"
	}
	return v
}

// Semver 表示解析后的语义化版本号（major.minor.patch[-prerelease]）。
type Semver struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

// ParseSemver 解析形如 "v1.8.0"、"1.8.0-rc.1" 或 "v1.8.0+build" 的语义化版本号。
func ParseSemver(raw string) (Semver, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Semver{}, false
	}
	if s[0] == 'v' || s[0] == 'V' {
		s = s[1:]
	}
	// 忽略 +build 元数据（按 SemVer 2.0.0 不参与版本优先级比较）。
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
		if pre == "" {
			return Semver{}, false
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return Semver{}, false
	}
	nums := make([]int, 3)
	for i, p := range parts {
		if p == "" {
			return Semver{}, false
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return Semver{}, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return Semver{}, false
		}
		nums[i] = n
	}
	return Semver{
		Major:      nums[0],
		Minor:      nums[1],
		Patch:      nums[2],
		Prerelease: pre,
	}, true
}

// CompareSemver 比较两个语义化版本号：a < b 返回 -1，a == b 返回 0，a > b 返回 1。
// 任意一方非合法语义化版本（如 "dev"）时返回 (0, false)。
func CompareSemver(a, b string) (int, bool) {
	va, okA := ParseSemver(a)
	vb, okB := ParseSemver(b)
	if !okA || !okB {
		return 0, false
	}
	if va.Major != vb.Major {
		return cmpInt(va.Major, vb.Major), true
	}
	if va.Minor != vb.Minor {
		return cmpInt(va.Minor, vb.Minor), true
	}
	if va.Patch != vb.Patch {
		return cmpInt(va.Patch, vb.Patch), true
	}
	if va.Prerelease == vb.Prerelease {
		return 0, true
	}
	// 正式版优先级高于同主次补丁号的预发布版。
	if va.Prerelease == "" {
		return 1, true
	}
	if vb.Prerelease == "" {
		return -1, true
	}
	return comparePrerelease(va.Prerelease, vb.Prerelease), true
}

// HasNewerVersion 判断 latest 是否高于 current，并标注 current 是否为开发构建（非正式 semver）。
func HasNewerVersion(current, latest string) (hasUpdate bool, currentIsDev bool) {
	if _, ok := ParseSemver(current); !ok {
		return false, true
	}
	cmp, ok := CompareSemver(current, latest)
	if !ok {
		return false, false
	}
	return cmp < 0, false
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func comparePrerelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		switch {
		case errA == nil && errB == nil:
			return cmpInt(na, nb)
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		default:
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(pa), len(pb))
}
