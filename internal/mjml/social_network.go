package mjml

import "strings"

// socialNetwork is one entry of the social network table
// (mj_social_element/network.rs).
type socialNetwork struct {
	backgroundColor string
	shareURL        string // "" = none
	icon            string
}

func (n *socialNetwork) shareURLFor(url string) Opt[string] {
	if n.shareURL == "" {
		return Opt[string]{}
	}
	return Some(strings.ReplaceAll(n.shareURL, "[[URL]]", url))
}

func (n *socialNetwork) iconSrc(origin string) string { return origin + n.icon }

var socialNetworks = map[string]socialNetwork{
	"dribbble":   {"#D95988", "", "dribbble.png"},
	"facebook":   {"#3b5998", "https://www.facebook.com/sharer/sharer.php?u=[[URL]]", "facebook.png"},
	"github":     {"#000000", "", "github.png"},
	"google":     {"#dc4e41", "https://plus.google.com/share?url=[[URL]]", "google-plus.png"},
	"instagram":  {"#3f729b", "", "instagram.png"},
	"linkedin":   {"#0077b5", "https://www.linkedin.com/shareArticle?mini=true&url=[[URL]]&title=&summary=&source=", "linkedin.png"},
	"medium":     {"#000000", "", "medium.png"},
	"pinterest":  {"#bd081c", "https://pinterest.com/pin/create/button/?url=[[URL]]&media=&description=", "pinterest.png"},
	"snapchat":   {"#FFFA54", "", "snapchat.png"},
	"soundcloud": {"#EF7F31", "", "soundcloud.png"},
	"tumblr":     {"#344356", "https://www.tumblr.com/widgets/share/tool?canonicalUrl=[[URL]]", "tumblr.png"},
	"twitter":    {"#55acee", "https://twitter.com/intent/tweet?url=[[URL]]", "twitter.png"},
	"vimeo":      {"#53B4E7", "", "vimeo.png"},
	"web":        {"#4BADE9", "", "web.png"},
	"xing":       {"#296366", "https://www.xing.com/app/user?op=share&url=[[URL]]", "xing.png"},
	"youtube":    {"#EB3323", "", "youtube.png"},
	"x":          {"#000000", "https://twitter.com/intent/tweet?url=[[URL]]", "twitter-x.png"},
}

// findSocialNetwork is SocialNetwork::find: a "-noshare" suffix drops the
// share url.
func findSocialNetwork(name string) *socialNetwork {
	noshare := false
	if strings.HasSuffix(name, "-noshare") {
		name = name[:len(name)-8]
		noshare = true
	}
	n, ok := socialNetworks[name]
	if !ok {
		return nil
	}
	if noshare {
		n.shareURL = ""
	}
	return &n
}
