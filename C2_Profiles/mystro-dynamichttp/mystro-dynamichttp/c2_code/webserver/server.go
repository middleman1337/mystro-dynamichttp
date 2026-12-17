package webserver

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	mythicConfig "github.com/middleman1337/mystro-container/config"
	"github.com/middleman1337/mystro-container/logging"
)

const profileName = "mystro-dynamichttp"

// route is one request the profile answers.
type route struct {
	method     string
	pattern    *regexp.Regexp
	message    AgentMessage
	location   string
	name       string
	transforms []Transform
}

// Server is the listener of the profile.
type Server struct {
	instance InstanceConfig
	client   *http.Client
	routes   []route
}

// MaxBodyBytes bounds the body the profile takes from a client and the
// answer it takes from the team server.
const MaxBodyBytes = 16 << 20

// Start brings the listener of one instance up.
func Start(instance InstanceConfig) error {
	server := &Server{
		instance: instance,
		client: &http.Client{
			Timeout: 60 * time.Second,
			CheckRedirect: func(request *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	if err := server.buildRoutes(); err != nil {
		return err
	}
	address := fmt.Sprintf("%s:%d", server.address(), instance.Port)
	handler := http.HandlerFunc(server.handle)
	var listener http.Handler = handler
	logging.LogInfo("[+] the profile listens on", "address", address)
	httpServer := &http.Server{
		Addr:              address,
		Handler:           listener,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	if instance.UseSSL {
		return httpServer.ListenAndServeTLS(instance.CertPath, instance.KeyPath)
	}
	return httpServer.ListenAndServe()
}

func (s *Server) address() string {
	if s.instance.BindIP != "" {
		return s.instance.BindIP
	}
	return "0.0.0.0"
}

// buildRoutes reads the requests of the agent out of the configuration.
func (s *Server) buildRoutes() error {
	for _, method := range []string{"GET", "POST"} {
		for _, message := range s.instance.Method(method).AgentMessage {
			pattern, err := patternOf(message.URI)
			if err != nil {
				return err
			}
			entry := route{method: method, pattern: pattern, message: message}
			switch {
			case hasValue(message.QueryParameters, "message"):
				block := blockWithValue(message.QueryParameters, "message")
				entry.location = "query"
				entry.name = block.Name
				entry.transforms = block.Transforms
			case hasValue(message.Cookies, "message"):
				block := blockWithValue(message.Cookies, "message")
				entry.location = "cookie"
				entry.name = block.Name
				entry.transforms = block.Transforms
			case hasValue(message.URLFunctions, "message"):
				block := blockWithValue(message.URLFunctions, "message")
				entry.location = "uri"
				entry.transforms = block.Transforms
			default:
				entry.location = "body"
				entry.transforms = message.Body
			}
			s.routes = append(s.routes, entry)
			logging.LogInfo("[+] the profile answers", "method", method, "uri", message.URI, "message", entry.location)
		}
	}
	return nil
}

// handle answers one request of the agent.
func (s *Server) handle(writer http.ResponseWriter, request *http.Request) {
	for _, entry := range s.routes {
		if entry.method != request.Method {
			continue
		}
		matched := entry.pattern.FindStringSubmatch(request.URL.Path)
		if matched == nil {
			continue
		}
		value, err := s.messageOf(request, entry, matched)
		if err != nil {
			logging.LogError(err, "[!] the profile could not read the message of the agent")
			s.noMatch(writer, request)
			return
		}
		message, err := ReverseTransforms([]byte(value), entry.transforms)
		if err != nil {
			logging.LogError(err, "[!] the profile could not undo the transformation of the message")
			s.noMatch(writer, request)
			return
		}
		answer, status, err := s.forward(message)
		if err != nil {
			logging.LogError(err, "[!] the profile could not reach the team server")
			s.noMatch(writer, request)
			return
		}
		body, err := ApplyTransforms(answer, s.instance.Method(request.Method).ServerBody)
		if err != nil {
			logging.LogError(err, "[!] the profile could not shape the answer of the server")
			s.noMatch(writer, request)
			return
		}
		for name, value := range s.instance.Method(request.Method).ServerHeaders {
			writer.Header().Set(name, value)
		}
		for name, value := range s.instance.Method(request.Method).ServerCookies {
			http.SetCookie(writer, &http.Cookie{Name: name, Value: value})
		}
		writer.WriteHeader(status)
		if _, err = writer.Write(body); err != nil {
			logging.LogError(err, "[!] the profile could not answer the agent")
		}
		return
	}
	s.noMatch(writer, request)
}

// messageOf reads the message of the agent out of the request.
func (s *Server) messageOf(request *http.Request, entry route, matched []string) (string, error) {
	switch entry.location {
	case "query":
		if !request.URL.Query().Has(entry.name) {
			return "", fmt.Errorf("the request holds no query parameter %s", entry.name)
		}
		return request.URL.Query().Get(entry.name), nil
	case "cookie":
		cookie, err := request.Cookie(entry.name)
		if err != nil {
			return "", err
		}
		return cookie.Value, nil
	case "uri":
		if len(matched) < 2 {
			return "", fmt.Errorf("the path of the request holds no message")
		}
		return matched[1], nil
	default:
		body, err := io.ReadAll(io.LimitReader(request.Body, MaxBodyBytes))
		if err != nil {
			return "", err
		}
		request.Body.Close()
		return string(body), nil
	}
}

// forward hands the message of the agent to the team server.
func (s *Server) forward(message []byte) ([]byte, int, error) {
	address := fmt.Sprintf("http://%s:%d/agent_message",
		mythicConfig.MythicConfig.MythicServerHost, mythicConfig.MythicConfig.MythicServerPort)
	request, err := http.NewRequest("POST", address, bytes.NewReader(message))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("mythic", profileName)
	request.Header.Set("x-forwarded-for", request.RemoteAddr)
	request.Header.Set("x-forwarded-url", request.URL.String())
	response, err := s.client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxBodyBytes))
	if err != nil {
		return nil, 0, err
	}
	return body, response.StatusCode, nil
}

// noMatch answers a request the profile does not know.
func (s *Server) noMatch(writer http.ResponseWriter, request *http.Request) {
	switch s.instance.NoMatch.Action {
	case "redirect":
		http.Redirect(writer, request, s.instance.NoMatch.Redirect, http.StatusFound)
	case "proxy_get", "proxy_post":
		target := s.instance.NoMatch.ProxyGet
		status := s.instance.NoMatch.ProxyGet.Status
		if s.instance.NoMatch.Action == "proxy_post" {
			target = s.instance.NoMatch.ProxyPost
			status = s.instance.NoMatch.ProxyPost.Status
		}
		body, err := s.fetch(target.URL, request)
		if err != nil {
			logging.LogError(err, "[!] the profile could not reach the address of the decoy")
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		writer.WriteHeader(status)
		writer.Write(body)
	default:
		content, err := s.decoyFile()
		if err != nil {
			logging.LogError(err, "[!] the profile could not read the decoy file")
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		writer.WriteHeader(s.instance.NoMatch.ReturnFile.Status)
		writer.Write(content)
	}
}

// fetch reads the address the decoy points at.
func (s *Server) fetch(address string, request *http.Request) ([]byte, error) {
	if address == "" {
		return nil, fmt.Errorf("the decoy has no address")
	}
	outgoing, err := http.NewRequest(request.Method, address, request.Body)
	if err != nil {
		return nil, err
	}
	response, err := s.client.Do(outgoing)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(io.LimitReader(response.Body, MaxBodyBytes))
}

// decoyFile reads the file the profile shows to everything that is not the
// agent.
func (s *Server) decoyFile() ([]byte, error) {
	name := s.instance.NoMatch.ReturnFile.Name
	if name == "" {
		return []byte("not found"), nil
	}
	return readFileNear(name)
}

// patternOf turns the path of the agent into a pattern of the server.  A
// piece of the path between brackets is a placeholder and matches one piece
// of the path.
func patternOf(uri string) (*regexp.Regexp, error) {
	if uri == "" {
		return nil, fmt.Errorf("the configuration of the agent carries an empty path")
	}
	pattern := "^"
	rest := uri
	for {
		start := strings.Index(rest, "<")
		if start < 0 {
			pattern += regexp.QuoteMeta(rest)
			break
		}
		end := strings.Index(rest[start:], ">")
		if end < 0 {
			pattern += regexp.QuoteMeta(rest)
			break
		}
		pattern += regexp.QuoteMeta(rest[:start])
		pattern += "([^/]+)"
		rest = rest[start+end+1:]
	}
	pattern += "$"
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return compiled, nil
}

// hasValue tells whether one of the blocks carries the message of the agent.
func hasValue(blocks []ModifyBlock, value string) bool {
	for _, block := range blocks {
		if block.Value == value {
			return true
		}
	}
	return false
}

// blockWithValue returns the block that carries the message of the agent.
func blockWithValue(blocks []ModifyBlock, value string) ModifyBlock {
	for _, block := range blocks {
		if block.Value == value {
			return block
		}
	}
	return ModifyBlock{}
}
