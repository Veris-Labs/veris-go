package veris

import (
	"context"
	"sync"
)

// AkamaiBMPIOSSolveSession maintains the encrypted state for a sequence of
// one-call Akamai BMP iOS solves on the same device. Solves on one session are
// serialized; separate sessions can be used concurrently.
type AkamaiBMPIOSSolveSession struct {
	client *Client
	mu     sync.Mutex

	bmpVersion string
	appPackage string
	appVersion string
	language   string

	iosVersion        string
	minIOSVersion     string
	maxIOSVersion     string
	model             string
	useFullDevicePool bool

	proxy   string
	session string

	cookies  []AkamaiBMPIOSCookie
	metadata AkamaiBMPIOSMetadata
}

// AkamaiBMPIOSSolveSession returns a new session for the one-call Akamai BMP
// iOS flow, where the API fetches the target's challenge through a proxy and
// returns the sensor and cookies. It does not make an API request. Configure it
// with the With methods before the first Solve. For the legacy flow where the
// caller fetches get_params and the challenge itself, use AkamaiBMPIOSSession.
//
// proxyURL is the proxy the launch runs through, also when resuming with
// WithSession. It is a URL in the form protocol://username:password@host:port;
// http, https, socks4, socks5 and socks5h are supported.
func (c *Client) AkamaiBMPIOSSolveSession(bmpVersion, appPackage, appVersion, proxyURL string) *AkamaiBMPIOSSolveSession {
	return &AkamaiBMPIOSSolveSession{
		client:     c,
		bmpVersion: bmpVersion,
		appPackage: appPackage,
		appVersion: appVersion,
		proxy:      proxyURL,
	}
}

func (s *AkamaiBMPIOSSolveSession) WithLanguage(language string) *AkamaiBMPIOSSolveSession {
	s.language = language
	return s
}

// WithIOSVersion restricts device selection to an exact iOS version. It takes
// precedence over WithIOSVersionRange. Ignored when WithSession is supplied.
func (s *AkamaiBMPIOSSolveSession) WithIOSVersion(version string) *AkamaiBMPIOSSolveSession {
	s.iosVersion = version
	return s
}

// WithIOSVersionRange restricts device selection to an inclusive iOS version
// range. An empty minimum or maximum leaves that side of the range unbounded.
// It is ignored when WithIOSVersion or WithSession is supplied.
func (s *AkamaiBMPIOSSolveSession) WithIOSVersionRange(minimum, maximum string) *AkamaiBMPIOSSolveSession {
	s.minIOSVersion = minimum
	s.maxIOSVersion = maximum
	return s
}

// WithModel restricts device selection to the given model identifier.
// Model identifiers are typically of the form "iPhone14,2". Ignored when
// WithSession is supplied.
func (s *AkamaiBMPIOSSolveSession) WithModel(model string) *AkamaiBMPIOSSolveSession {
	s.model = model
	return s
}

// WithUseFullDevicePool uses the full device pool instead of the curated
// subset. Ignored when WithSession is supplied.
func (s *AkamaiBMPIOSSolveSession) WithUseFullDevicePool(enabled bool) *AkamaiBMPIOSSolveSession {
	s.useFullDevicePool = enabled
	return s
}

// WithSession resumes from the encrypted state returned by an earlier
// session's State, reusing the same device, launch timings, challenge, tokens,
// cookies and IP. A resumed session's Cookies and Metadata stay empty, because
// only a session's first solve returns them.
func (s *AkamaiBMPIOSSolveSession) WithSession(session string) *AkamaiBMPIOSSolveSession {
	s.session = session
	return s
}

// State returns the session's current encrypted state, for resuming it later
// with WithSession.
func (s *AkamaiBMPIOSSolveSession) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.session
}

// AkamaiBMPIOSCookie is a cookie the target set during the launch.
type AkamaiBMPIOSCookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain,omitempty"`
	Path     string `json:"path,omitempty"`
	Expires  int64  `json:"expires,omitempty"` // Unix seconds; zero for a session cookie.
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"httpOnly"`
}

// AkamaiBMPIOSMetadata is the public metadata of the selected device.
type AkamaiBMPIOSMetadata struct {
	Name       string `json:"name"`
	Model      string `json:"model"`
	IOSVersion string `json:"iosVersion"`
}

// Cookies returns the cookies the target set during the session's first solve.
func (s *AkamaiBMPIOSSolveSession) Cookies() []AkamaiBMPIOSCookie {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.cookies
}

// Metadata returns the selected device's metadata from the session's first
// solve.
func (s *AkamaiBMPIOSSolveSession) Metadata() AkamaiBMPIOSMetadata {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.metadata
}

// Solve makes one charged request and returns the sensor to send on the
// protected request. The first Solve records the target's cookies and the
// device metadata on the session; later calls reuse the same device. The
// session advances only when the request succeeds.
func (s *AkamaiBMPIOSSolveSession) Solve(ctx context.Context) (string, ReportData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	request := struct {
		BmpVersion string `json:"bmpVersion"`
		AppPackage string `json:"appPackage"`
		AppVersion string `json:"appVersion"`
		Language   string `json:"language,omitempty"`

		Proxy   string `json:"proxy"`
		Session string `json:"session,omitempty"`

		IOSVersion        string `json:"iosVersion,omitempty"`
		MinIOSVersion     string `json:"minIosVersion,omitempty"`
		MaxIOSVersion     string `json:"maxIosVersion,omitempty"`
		Model             string `json:"model,omitempty"`
		UseFullDevicePool bool   `json:"useFullDevicePool,omitempty"`
	}{
		BmpVersion:        s.bmpVersion,
		AppPackage:        s.appPackage,
		AppVersion:        s.appVersion,
		Language:          s.language,
		Proxy:             s.proxy,
		Session:           s.session,
		IOSVersion:        s.iosVersion,
		MinIOSVersion:     s.minIOSVersion,
		MaxIOSVersion:     s.maxIOSVersion,
		Model:             s.model,
		UseFullDevicePool: s.useFullDevicePool,
	}

	var response struct {
		Cookies    []AkamaiBMPIOSCookie  `json:"cookies"`
		Metadata   *AkamaiBMPIOSMetadata `json:"metadata"`
		Sensor     string                `json:"sensor"`
		ReportData ReportData            `json:"reportData"`
		Session    string                `json:"session"`
	}

	if err := s.client.post(ctx, akamaiBMPIOSSolveEndpoint, nil, request, &response); err != nil {
		return "", "", err
	}

	if response.Metadata != nil {
		s.cookies = response.Cookies
		s.metadata = *response.Metadata
	}

	s.session = response.Session

	return response.Sensor, response.ReportData, nil
}
