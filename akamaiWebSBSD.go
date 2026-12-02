package veris

import (
	"context"
	"encoding/base64"
	"sync"
)

// AkamaiWebSBSDSession maintains the opaque state required for a coherent
// sequence of Akamai Web SBSD sensors. Calls on one session are serialized;
// separate sessions can be used concurrently.
type AkamaiWebSBSDSession struct {
	client *Client
	mu     sync.Mutex

	userAgent   string
	scriptURL   string
	scriptBytes []byte
	language    string
	ip          string

	session string
}

func (c *Client) SolveAkamaiWebSBSDChallenge(
	ctx context.Context,
	userAgent string,
	scriptURL string,
	scriptBytes []byte,
	language string,
	pageURL string,
	cookie string,
) (string, ReportData, error) {
	return c.AkamaiWebSBSDSession(userAgent, scriptURL, scriptBytes, language).Sensor(ctx, pageURL, cookie)
}

// AkamaiWebSBSDSession returns a new Akamai Web SBSD session. It does not make
// an API request. Configure it with the With methods before the first Sensor.
// language is the browser's Accept-Language header value.
func (c *Client) AkamaiWebSBSDSession(userAgent, scriptURL string, scriptBytes []byte, language string) *AkamaiWebSBSDSession {
	return &AkamaiWebSBSDSession{
		client:      c,
		userAgent:   userAgent,
		scriptURL:   scriptURL,
		scriptBytes: scriptBytes,
		language:    language,
	}
}

func (s *AkamaiWebSBSDSession) WithIP(ip string) *AkamaiWebSBSDSession {
	s.ip = ip
	return s
}

// Sensor makes one charged Akamai Web SBSD sensor-generation request.
func (s *AkamaiWebSBSDSession) Sensor(ctx context.Context, pageURL, cookie string) (string, ReportData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	request := struct {
		PageURL      string `json:"pageUrl"`
		ScriptURL    string `json:"scriptUrl"`
		ScriptBase64 string `json:"scriptBase64,omitempty"`
		Cookie       string `json:"cookie"`
		Language     string `json:"language"`
		UserAgent    string `json:"userAgent"`
		Session      string `json:"session,omitempty"`
		Ip           string `json:"ip,omitempty"`
	}{
		PageURL:   pageURL,
		ScriptURL: s.scriptURL,
		Cookie:    cookie,
		Language:  s.language,
		UserAgent: s.userAgent,
		Session:   s.session,
		Ip:        s.ip,
	}

	if s.session == "" {
		request.ScriptBase64 = base64.StdEncoding.EncodeToString(s.scriptBytes)
	}

	var response struct {
		Sensor     string     `json:"sensor"`
		Session    string     `json:"session"`
		ReportData ReportData `json:"reportData"`
	}

	if err := s.client.post(ctx, akamaiWebSBSDSensorEndpoint, nil, request, &response); err != nil {
		return "", "", err
	}

	s.session = response.Session

	return response.Sensor, response.ReportData, nil
}
