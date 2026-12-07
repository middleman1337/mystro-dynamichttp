package webserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Transform is one step of a malleable transformation.
type Transform struct {
	Function   string   `json:"function"`
	Parameters []string `json:"parameters"`
}

// ModifyBlock is a named value with transformations of its own.
type ModifyBlock struct {
	Name       string      `json:"name"`
	Value      string      `json:"value"`
	Transforms []Transform `json:"transforms"`
}

// AgentMessage describes one request the agent makes.
type AgentMessage struct {
	URLs            []string          `json:"urls"`
	URI             string            `json:"uri"`
	URLFunctions    []ModifyBlock     `json:"urlFunctions"`
	AgentHeaders    map[string]string `json:"AgentHeaders"`
	QueryParameters []ModifyBlock     `json:"QueryParameters"`
	Cookies         []ModifyBlock     `json:"Cookies"`
	Body            []Transform       `json:"Body"`
}

// MethodConfig is the configuration of one method, both the shape of the
// request of the agent and the shape of the answer of the server.
type MethodConfig struct {
	ServerBody    []Transform       `json:"ServerBody"`
	ServerHeaders map[string]string `json:"ServerHeaders"`
	ServerCookies map[string]string `json:"ServerCookies"`
	AgentMessage  []AgentMessage    `json:"AgentMessage"`
}

// NoMatchFile is the file the server answers with when nothing matches.
type NoMatchFile struct {
	Name   string `json:"name"`
	Status int    `json:"status"`
}

// NoMatchProxy is the address the server proxies to when nothing matches.
type NoMatchProxy struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
}

// NoMatchConfig is what the server does with a request it does not know.
type NoMatchConfig struct {
	Action     string       `json:"action"`
	Redirect   string       `json:"redirect"`
	ProxyGet   NoMatchProxy `json:"proxy_get"`
	ProxyPost  NoMatchProxy `json:"proxy_post"`
	ReturnFile NoMatchFile  `json:"return_file"`
}

// InstanceConfig is one listener of the profile.
type InstanceConfig struct {
	Port     int           `json:"port"`
	BindIP   string        `json:"bind_ip"`
	Debug    bool          `json:"debug"`
	UseSSL   bool          `json:"use_ssl"`
	KeyPath  string        `json:"key_path"`
	CertPath string        `json:"cert_path"`
	NoMatch  NoMatchConfig `json:"no_match"`
	GET      MethodConfig  `json:"GET"`
	POST     MethodConfig  `json:"POST"`
}

// Config is the configuration of the whole profile.
type Config struct {
	Instances []InstanceConfig `json:"instances"`
}

// Method returns the configuration of a method of the instance.
func (i *InstanceConfig) Method(method string) MethodConfig {
	if method == "POST" {
		return i.POST
	}
	return i.GET
}

// LoadConfig reads the configuration of the profile from its file.
func LoadConfig(path string) (*Config, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	loaded := Config{}
	if err = json.Unmarshal(contents, &loaded); err != nil {
		return nil, err
	}
	if len(loaded.Instances) == 0 {
		return nil, fmt.Errorf("the configuration of the profile carries no instance")
	}
	return &loaded, nil
}

// ConfigPath is the place the configuration of the profile lives, next to the
// binary of the server.
func ConfigPath() string {
	executable, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(executable), "config.json")
}
