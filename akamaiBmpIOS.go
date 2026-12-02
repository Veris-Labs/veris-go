package veris

import (
	"context"
	"encoding/base64"
	"net/url"
	"sync"
)

// AkamaiBMPIOSSession maintains the opaque state required for a coherent
// sequence of Akamai BMP iOS sensors. Sensor generations on one session are
// serialized; separate sessions can be used concurrently.
type AkamaiBMPIOSSession struct {
	client *Client

	bmpVersion  string
	appPackage  string
	appVersion  string
	language    string
	udid        string
	startMillis int64
	model       string
	iosVersion  string

	mu    sync.Mutex
	state string
}

// akamaiBMPIOSSessionBuilder configures optional iOS device-selection and
// sensor-generation values before a session is created.
type akamaiBMPIOSSessionBuilder struct {
	client *Client

	bmpVersion string
	appPackage string
	appVersion string
	language   string
	ip         string

	iosVersion        string
	minIOSVersion     string
	maxIOSVersion     string
	model             string
	useFullDevicePool bool
}

// AkamaiBMPIOSSession returns a builder for a new Akamai BMP iOS session. It
// does not make an API request and therefore does not accept a context. Complete
// the builder with Create, which makes the session-initialization request. This
// is the legacy init/sensor flow where the caller fetches the target's challenge
// itself; see AkamaiBMPIOSSolveSession for the one-call flow.
func (c *Client) AkamaiBMPIOSSession(bmpVersion, appPackage, appVersion string) akamaiBMPIOSSessionBuilder {
	return akamaiBMPIOSSessionBuilder{
		client:     c,
		bmpVersion: bmpVersion,
		appPackage: appPackage,
		appVersion: appVersion,
	}
}

func (b akamaiBMPIOSSessionBuilder) WithLanguage(language string) akamaiBMPIOSSessionBuilder {
	b.language = language
	return b
}

// WithIOSVersion restricts device selection to an exact iOS version. It takes
// precedence over WithIOSVersionRange.
func (b akamaiBMPIOSSessionBuilder) WithIOSVersion(version string) akamaiBMPIOSSessionBuilder {
	b.iosVersion = version
	return b
}

// WithIOSVersionRange restricts device selection to an inclusive iOS version
// range. An empty minimum or maximum leaves that side of the range unbounded.
// It is ignored when WithIOSVersion is supplied.
func (b akamaiBMPIOSSessionBuilder) WithIOSVersionRange(minimum, maximum string) akamaiBMPIOSSessionBuilder {
	b.minIOSVersion = minimum
	b.maxIOSVersion = maximum
	return b
}

// WithModel restricts device selection to the given model identifier.
// Model identifiers are typically of the form "iPhone14,2".
func (b akamaiBMPIOSSessionBuilder) WithModel(model string) akamaiBMPIOSSessionBuilder {
	b.model = model
	return b
}

// WithIP supplies the exit IP Create stores for timezone resolution.
func (b akamaiBMPIOSSessionBuilder) WithIP(ip string) akamaiBMPIOSSessionBuilder {
	b.ip = ip
	return b
}

// WithUseFullDevicePool uses the full device pool instead of the curated
// subset.
func (b akamaiBMPIOSSessionBuilder) WithUseFullDevicePool(enabled bool) akamaiBMPIOSSessionBuilder {
	b.useFullDevicePool = enabled
	return b
}

// Create makes the API request that initializes an Akamai BMP iOS session. It
// is not charged. The returned session owns the selected device and all opaque
// sensor state.
func (b akamaiBMPIOSSessionBuilder) Create(ctx context.Context) (*AkamaiBMPIOSSession, error) {
	query := url.Values{}
	if b.iosVersion != "" {
		query.Set("iosVersion", b.iosVersion)
	}
	if b.minIOSVersion != "" {
		query.Set("minIosVersion", b.minIOSVersion)
	}
	if b.maxIOSVersion != "" {
		query.Set("maxIosVersion", b.maxIOSVersion)
	}
	if b.model != "" {
		query.Set("model", b.model)
	}
	if b.ip != "" {
		query.Set("ip", b.ip)
	}
	if b.useFullDevicePool {
		query.Set("useFullDevicePool", "true")
	}

	var response struct {
		Metadata struct {
			UDID        string `json:"udid"`
			StartMillis int64  `json:"startMillis"`
			Model       string `json:"model"`
			IOSVersion  string `json:"iosVersion"`
		} `json:"metadata"`
		Session string `json:"session"`
	}
	if err := b.client.get(ctx, akamaiBMPIOSInitEndpoint, query, &response); err != nil {
		return nil, err
	}

	return &AkamaiBMPIOSSession{
		client:      b.client,
		bmpVersion:  b.bmpVersion,
		appPackage:  b.appPackage,
		appVersion:  b.appVersion,
		language:    b.language,
		udid:        response.Metadata.UDID,
		startMillis: response.Metadata.StartMillis,
		model:       response.Metadata.Model,
		iosVersion:  response.Metadata.IOSVersion,
		state:       response.Session,
	}, nil
}

// UDID returns the generated uppercase device identifier for the session.
func (s *AkamaiBMPIOSSession) UDID() string {
	return s.udid
}

// StartMillis returns the session's BMP SDK start timestamp in milliseconds,
// the starttime of /_sec/sdk_challenge.js.
func (s *AkamaiBMPIOSSession) StartMillis() int64 {
	return s.startMillis
}

// Model returns the selected device model identifier.
func (s *AkamaiBMPIOSSession) Model() string {
	return s.model
}

// IOSVersion returns the selected device's iOS version.
func (s *AkamaiBMPIOSSession) IOSVersion() string {
	return s.iosVersion
}

// akamaiBMPIOSSensorBuilder configures optional challenge data for one sensor
// generation.
type akamaiBMPIOSSensorBuilder struct {
	session        *AkamaiBMPIOSSession
	paramsBytes    []byte
	dciScriptBytes []byte
	cfiString      string
	cprToken       string
	sts            string
}

// Sensor returns a builder for one sensor generation.
// Complete the builder with Generate(ctx), which makes
// one charged sensor-generation request and updates the
// session's internal state only when that request succeeds.
func (s *AkamaiBMPIOSSession) Sensor() akamaiBMPIOSSensorBuilder {
	return akamaiBMPIOSSensorBuilder{session: s}
}

// WithParamsBytes supplies the JSON response from Akamai's /_bm/get_params
// endpoint.
func (b akamaiBMPIOSSensorBuilder) WithParamsBytes(paramsBytes []byte) akamaiBMPIOSSensorBuilder {
	b.paramsBytes = paramsBytes
	return b
}

// WithDCIScriptBytes supplies the DCI JavaScript source.
func (b akamaiBMPIOSSensorBuilder) WithDCIScriptBytes(scriptBytes []byte) akamaiBMPIOSSensorBuilder {
	b.dciScriptBytes = scriptBytes
	return b
}

// WithCFIString supplies the CFI string the session reports. Once set it is
// kept for later sensors on the session.
func (b akamaiBMPIOSSensorBuilder) WithCFIString(cfiString string) akamaiBMPIOSSensorBuilder {
	b.cfiString = cfiString
	return b
}

// WithCPRToken supplies the token from Akamai's /_bm/get_info response. Once
// set it is kept for later sensors on the session.
func (b akamaiBMPIOSSensorBuilder) WithCPRToken(cprToken string) akamaiBMPIOSSensorBuilder {
	b.cprToken = cprToken
	return b
}

// WithSTS supplies the sts from Akamai's /_bm/get_info response. Once set it
// is kept for later sensors on the session.
func (b akamaiBMPIOSSensorBuilder) WithSTS(sts string) akamaiBMPIOSSensorBuilder {
	b.sts = sts
	return b
}

// Generate makes one charged sensor-generation request.
func (b akamaiBMPIOSSensorBuilder) Generate(ctx context.Context) (string, ReportData, error) {
	b.session.mu.Lock()
	defer b.session.mu.Unlock()

	request := struct {
		BmpVersion      string `json:"bmpVersion"`
		AppPackage      string `json:"appPackage"`
		AppVersion      string `json:"appVersion"`
		Language        string `json:"language,omitempty"`
		ParamsBase64    string `json:"paramsBase64,omitempty"`
		DciScriptBase64 string `json:"dciScriptBase64,omitempty"`
		CfiString       string `json:"cfiString,omitempty"`
		CprToken        string `json:"cprToken,omitempty"`
		Sts             string `json:"sts,omitempty"`
		Session         string `json:"session"`
	}{
		BmpVersion:      b.session.bmpVersion,
		AppPackage:      b.session.appPackage,
		AppVersion:      b.session.appVersion,
		Language:        b.session.language,
		ParamsBase64:    base64.StdEncoding.EncodeToString(b.paramsBytes),
		DciScriptBase64: base64.StdEncoding.EncodeToString(b.dciScriptBytes),
		CfiString:       b.cfiString,
		CprToken:        b.cprToken,
		Sts:             b.sts,
		Session:         b.session.state,
	}

	var response struct {
		Sensor     string     `json:"sensor"`
		Session    string     `json:"session"`
		ReportData ReportData `json:"reportData"`
	}

	if err := b.session.client.post(ctx, akamaiBMPIOSSensorEndpoint, nil, request, &response); err != nil {
		return "", "", err
	}

	b.session.state = response.Session

	return response.Sensor, response.ReportData, nil
}
