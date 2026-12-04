package control

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"syscall"
	"time"
)

// An AI program can name an address a medium is fetched from. The address
// is untrusted: only http and https on the public internet are fetched (no
// loopback, private, link-local or shared addresses, checked for every
// address actually connected to, also after redirects), with time limits
// and the upload size limit.

const (
	fetchTimeout   = 2 * time.Minute
	fetchRedirects = 5
)

// sharedAddrs are ranges that are not on the public internet but that
// netip does not call private: carrier-grade NAT, benchmarking, the
// documentation ranges, NAT64.
var sharedAddrs = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
}

// publicAddr: ip is an address on the public internet.
func publicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range sharedAddrs {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var errNotPublic = errors.New("the address is not on the public internet")

func (s *Service) fetchClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !s.fetchAddrOK(ip) {
			return errNotPublic
		}
		return nil
	}}
	return &http.Client{
		Timeout: fetchTimeout,
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            dialer.DialContext,
			TLSHandshakeTimeout:    15 * time.Second,
			ResponseHeaderTimeout:  30 * time.Second,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= fetchRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("redirected to an address that is not http or https")
			}
			return nil
		},
	}
}

// FetchMedium fetches a file from a public http or https address and
// stores it as a new medium, as UploadMedium does. name "" takes the name
// from the address.
func (s *Service) FetchMedium(ctx context.Context, a Actor, siteRef, address, name string, alt map[string]string) (Medium, error) {
	if _, err := s.site(ctx, a, siteRef); err != nil {
		return Medium{}, err
	}
	if err := needWriter(a); err != nil {
		return Medium{}, err
	}
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return Medium{}, errorf(Invalid, "the address must be an http or https address such as https://example.com/picture.jpg")
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Medium{}, errorf(Invalid, "the address must be an http or https address such as https://example.com/picture.jpg")
	}
	req.Header.Set("User-Agent", "OwnCMS/"+s.version)
	res, err := s.fetchClient().Do(req)
	if err != nil {
		if errors.Is(err, errNotPublic) {
			return Medium{}, errorf(Invalid, "files are only fetched from addresses on the public internet")
		}
		return Medium{}, errorf(Invalid, "the file could not be fetched from %s: %s", u.Host, plainFetchError(err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Medium{}, errorf(Invalid, "the file could not be fetched from %s: the server answered %s", u.Host, res.Status)
	}
	if res.ContentLength > s.maxUpload {
		return Medium{}, errorf(TooLarge, "the file is larger than %d MB", s.maxUpload>>20)
	}
	if strings.TrimSpace(name) == "" {
		name = nameFrom(res)
	}
	return s.UploadMedium(ctx, a, siteRef, NewMedium{Name: name, Body: res.Body, Alt: alt})
}

// nameFrom finds a file name in the answer's Content-Disposition, else in
// the address's path.
func nameFrom(res *http.Response) string {
	if _, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		return params["filename"]
	}
	if n, err := url.PathUnescape(path.Base(res.Request.URL.Path)); err == nil && n != "/" && n != "." {
		return n
	}
	return "file"
}

// plainFetchError says what went wrong without Go's wrapping.
func plainFetchError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "it took too long"
	case errors.Is(err, errNotPublic):
		return errNotPublic.Error()
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "the host name is not known"
	}
	return fmt.Sprint(err)
}
