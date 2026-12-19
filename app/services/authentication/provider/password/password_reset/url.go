package password_reset

import (
	"net/url"
	"path"
	"strings"

	"github.com/Southclaws/fault"
	"github.com/Southclaws/fault/fmsg"
	"github.com/Southclaws/fault/ftag"
)

var (
	ErrResetURLOriginMismatch = fault.New("password reset URL origin does not match the configured web address", ftag.With(ftag.InvalidArgument))
	ErrResetURLInvalid        = fault.New("password reset URL must be a plain frontend page path", ftag.With(ftag.InvalidArgument))
)

var backendPathPrefixes = []string{"/api", "/.well-known", "/mcp"}

type LinkTemplate struct {
	u  url.URL
	qp string
}

func (r *LinkTemplate) GetURL(token string) string {
	q := r.u.Query()

	q.Add(r.qp, token)

	r.u.RawQuery = q.Encode()

	return r.u.String()
}

func NewLinkTemplate(urlString string, tokenQueryParam string, allowed url.URL) (*LinkTemplate, error) {
	u, err := url.Parse(urlString)
	if err != nil {
		return nil, err
	}

	// reset token must only ever land on our own origin, never an attacker's host or over cleartext
	if u.Host == "" || !strings.EqualFold(u.Host, allowed.Host) || !strings.EqualFold(u.Scheme, allowed.Scheme) {
		return nil, fault.Wrap(ErrResetURLOriginMismatch,
			fmsg.WithDesc("origin mismatch", "The password reset link must point to this site."))
	}

	if u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || isBackendPath(u.Path) {
		return nil, fault.Wrap(ErrResetURLInvalid,
			fmsg.WithDesc("invalid reset url", "The password reset link must point to a page on this site."))
	}

	return &LinkTemplate{
		u:  *u,
		qp: tokenQueryParam,
	}, nil
}
func isBackendPath(p string) bool {
	cleaned := strings.ToLower(path.Clean("/" + strings.ReplaceAll(p, `\`, "/")))
	for _, prefix := range backendPathPrefixes {
		if cleaned == prefix || strings.HasPrefix(cleaned, prefix+"/") {
			return true
		}
	}
	return false
}
