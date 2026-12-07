package c2functions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	c2structs "github.com/middleman1337/mystro-container/c2_structs"
	"github.com/middleman1337/mystro-container/logging"
	"github.com/middleman1337/mystro-container/utils/sharedStructs"
)

const version = "0.0.1"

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

// AgentConfig is the configuration the agent carries.
type AgentConfig struct {
	GET  MethodConfig `json:"GET"`
	POST MethodConfig `json:"POST"`
}

// NoMatchFile is the file the server answers with when nothing matches.
type NoMatchFile struct {
	Name   string `json:"name"`
	Status int    `json:"status"`
}

// NoMatchConfig is what the server does with a request it does not know.
type NoMatchConfig struct {
	Action     string       `json:"action"`
	Redirect   string       `json:"redirect"`
	ReturnFile NoMatchFile  `json:"return_file"`
	ProxyGet   NoMatchProxy `json:"proxy_get"`
	ProxyPost  NoMatchProxy `json:"proxy_post"`
}

// NoMatchProxy is the address the server proxies to when nothing matches.
type NoMatchProxy struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
}

// InstanceConfig is one listener of the profile.
type InstanceConfig struct {
	Port     int           `json:"port"`
	BindIP   string        `json:"bind_ip"`
	Debug    bool          `json:"debug"`
	UseSSL   bool          `json:"use_ssl"`
	NoMatch  NoMatchConfig `json:"no_match"`
	GET      MethodConfig  `json:"GET"`
	POST     MethodConfig  `json:"POST"`
	Payloads map[string]string `json:"payloads"`
}

// ServerConfig is the configuration of the whole profile.
type ServerConfig struct {
	Instances []InstanceConfig `json:"instances"`
}

func agentConfigPath() string {
	return filepath.Join(".", "mystro-dynamichttp", "c2_code", "agent_config.json")
}

func serverConfigPath() string {
	return filepath.Join(".", "mystro-dynamichttp", "c2_code", "config.json")
}

// defaultAgentConfig reads the configuration the profile ships with.
func defaultAgentConfig() (string, error) {
	contents, err := os.ReadFile(agentConfigPath())
	if err != nil {
		return "", err
	}
	return string(contents), nil
}

// agentConfigFromMessage reads the configuration of the agent out of the
// parameters of the message, falling back to the configuration of the
// profile.
func agentConfigFromMessage(message *c2structs.C2Parameters) (string, error) {
	supplied, err := message.GetStringArg("raw_c2_config")
	if err != nil || strings.TrimSpace(supplied) == "" {
		return defaultAgentConfig()
	}
	return supplied, nil
}

// serverConfig reads the configuration of the server.
func serverConfig() (*ServerConfig, error) {
	contents, err := os.ReadFile(serverConfigPath())
	if err != nil {
		return nil, err
	}
	loaded := ServerConfig{}
	if err = json.Unmarshal(contents, &loaded); err != nil {
		return nil, err
	}
	if len(loaded.Instances) == 0 {
		return nil, errors.New("the profile carries no instance")
	}
	return &loaded, nil
}

// checkAgentConfig makes sure the configuration of the agent has the shape
// the profile understands.
func checkAgentConfig(agent *AgentConfig) error {
	for _, method := range []string{"GET", "POST"} {
		var messages []AgentMessage
		if method == "GET" {
			messages = agent.GET.AgentMessage
		} else {
			messages = agent.POST.AgentMessage
		}
		for _, message := range messages {
			if len(message.URLs) == 0 {
				return fmt.Errorf("the %s request of the agent names no address", method)
			}
			if message.URI == "" {
				return fmt.Errorf("the %s request of the agent names no path", method)
			}
			for _, block := range message.QueryParameters {
				if err := checkBlock(block); err != nil {
					return fmt.Errorf("the %s request of the agent has a broken query parameter: %w", method, err)
				}
			}
			for _, block := range message.Cookies {
				if err := checkBlock(block); err != nil {
					return fmt.Errorf("the %s request of the agent has a broken cookie: %w", method, err)
				}
			}
			for _, block := range message.URLFunctions {
				if err := checkBlock(block); err != nil {
					return fmt.Errorf("the %s request of the agent has a broken path function: %w", method, err)
				}
			}
			for _, step := range message.Body {
				if err := checkTransform(step); err != nil {
					return fmt.Errorf("the %s request of the agent has a broken body: %w", method, err)
				}
			}
		}
	}
	return nil
}

func checkBlock(block ModifyBlock) error {
	if block.Name == "" {
		return errors.New("a block has no name")
	}
	for _, step := range block.Transforms {
		if err := checkTransform(step); err != nil {
			return err
		}
	}
	return nil
}

func checkTransform(step Transform) error {
	switch strings.ToLower(step.Function) {
	case "base64":
		return nil
	case "prepend", "append":
		if len(step.Parameters) != 1 {
			return fmt.Errorf("the transformation %s needs exactly one parameter", step.Function)
		}
		return nil
	case "random_mixed", "random_number", "random_alpha":
		if len(step.Parameters) != 1 {
			return fmt.Errorf("the transformation %s needs exactly one length", step.Function)
		}
		return nil
	case "choose_random":
		if len(step.Parameters) == 0 {
			return fmt.Errorf("the transformation %s needs at least one choice", step.Function)
		}
		return nil
	default:
		return fmt.Errorf("unknown transformation: %s", step.Function)
	}
}

// checkServerMatch makes sure the server understands every request of the
// agent: the paths, the place of the message and the shape of the answer.
func checkServerMatch(server *ServerConfig, agent *AgentConfig) error {
	for _, instance := range server.Instances {
		for _, method := range []string{"GET", "POST"} {
			var serverMessages []AgentMessage
			var agentMessages []AgentMessage
			if method == "GET" {
				serverMessages = instance.GET.AgentMessage
				agentMessages = agent.GET.AgentMessage
			} else {
				serverMessages = instance.POST.AgentMessage
				agentMessages = agent.POST.AgentMessage
			}
			if len(serverMessages) == 0 {
				continue
			}
			if len(serverMessages) != len(agentMessages) {
				return fmt.Errorf("the %s requests of the agent (%d) and of the server (%d) do not match",
					method, len(agentMessages), len(serverMessages))
			}
			for index := range serverMessages {
				if serverMessages[index].URI != agentMessages[index].URI {
					return fmt.Errorf("the %s path of the agent (%s) and of the server (%s) do not match",
						method, agentMessages[index].URI, serverMessages[index].URI)
				}
				if locationOf(serverMessages[index]) != locationOf(agentMessages[index]) {
					return fmt.Errorf("the %s path %s carries the message in another place on the agent and on the server",
						method, agentMessages[index].URI)
				}
			}
		}
	}
	return nil
}

// locationOf tells where the message of the agent sits in a request.
func locationOf(message AgentMessage) string {
	for _, block := range message.QueryParameters {
		if block.Value == "message" {
			return "query"
		}
	}
	for _, block := range message.Cookies {
		if block.Value == "message" {
			return "cookie"
		}
	}
	for _, block := range message.URLFunctions {
		if block.Value == "message" {
			return "uri"
		}
	}
	return "body"
}

var dynamichttpc2definition = c2structs.C2Profile{
	Name:             "mystro-dynamichttp",
	Author:           "@its_a_feature_",
	Description:      fmt.Sprintf("Manipulate HTTP(S) requests and responses. Version: %s", version),
	IsP2p:            false,
	IsServerRouted:   true,
	ServerBinaryPath: filepath.Join(".", "mystro-dynamichttp", "c2_code", "mystro_dynamichttp_server"),
	ConfigCheckFunction: func(ctx context.Context, message c2structs.C2ConfigCheckMessage) c2structs.C2ConfigCheckMessageResponse {
		response := c2structs.C2ConfigCheckMessageResponse{Success: true}
		supplied, err := agentConfigFromMessage(&message.C2Parameters)
		if err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the profile could not read the configuration of the agent: %v", err)
			return response
		}
		agent := AgentConfig{}
		if err = json.Unmarshal([]byte(supplied), &agent); err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the configuration of the agent is not json: %v", err)
			return response
		}
		if err = checkAgentConfig(&agent); err != nil {
			response.Success = false
			response.Error = err.Error()
			return response
		}
		server, err := serverConfig()
		if err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the profile could not read its own configuration: %v", err)
			return response
		}
		if err = checkServerMatch(server, &agent); err != nil {
			response.Success = false
			response.Error = err.Error()
			return response
		}
		response.Message = "The agent and the server of the profile understand each other."
		return response
	},
	GetRedirectorRulesFunction: func(ctx context.Context, message c2structs.C2GetRedirectorRuleMessage) c2structs.C2GetRedirectorRuleMessageResponse {
		response := c2structs.C2GetRedirectorRuleMessageResponse{Success: true}
		supplied, err := agentConfigFromMessage(&message.C2Parameters)
		if err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the profile could not read the configuration of the agent: %v", err)
			return response
		}
		agent := AgentConfig{}
		if err = json.Unmarshal([]byte(supplied), &agent); err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the configuration of the agent is not json: %v", err)
			return response
		}
		output := "########################################\n"
		output += "## the paths of the agent, for the edge of the estate\n"
		for _, method := range []string{"GET", "POST"} {
			messages := agent.GET.AgentMessage
			if method == "POST" {
				messages = agent.POST.AgentMessage
			}
			for _, message := range messages {
				output += fmt.Sprintf("%s %s\n", method, message.URI)
				for name, value := range message.AgentHeaders {
					output += fmt.Sprintf("    header %s: %s\n", name, value)
				}
				for _, block := range message.QueryParameters {
					output += fmt.Sprintf("    query %s: %s\n", block.Name, block.Value)
				}
				for _, block := range message.Cookies {
					output += fmt.Sprintf("    cookie %s: %s\n", block.Name, block.Value)
				}
				output += fmt.Sprintf("    the message sits in the %s\n", locationOf(message))
			}
		}
		response.Message = output
		return response
	},
	GetIOCFunction: func(ctx context.Context, message c2structs.C2GetIOCMessage) c2structs.C2GetIOCMessageResponse {
		response := c2structs.C2GetIOCMessageResponse{Success: true}
		supplied, err := agentConfigFromMessage(&message.C2Parameters)
		if err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the profile could not read the configuration of the agent: %v", err)
			return response
		}
		agent := AgentConfig{}
		if err = json.Unmarshal([]byte(supplied), &agent); err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the configuration of the agent is not json: %v", err)
			return response
		}
		domains := map[string]bool{}
		uris := map[string]bool{}
		for _, method := range []string{"GET", "POST"} {
			messages := agent.GET.AgentMessage
			if method == "POST" {
				messages = agent.POST.AgentMessage
			}
			for _, message := range messages {
				uris[message.URI] = true
				for _, url := range message.URLs {
					domains[url] = true
				}
			}
		}
		for domain := range domains {
			response.IOCs = append(response.IOCs, c2structs.IOC{Type: "domain", IOC: domain})
		}
		for uri := range uris {
			response.IOCs = append(response.IOCs, c2structs.IOC{Type: "uri", IOC: uri})
		}
		return response
	},
	SampleMessageFunction: func(ctx context.Context, message c2structs.C2SampleMessageMessage) c2structs.C2SampleMessageResponse {
		response := c2structs.C2SampleMessageResponse{Success: true}
		supplied, err := agentConfigFromMessage(&message.C2Parameters)
		if err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the profile could not read the configuration of the agent: %v", err)
			return response
		}
		agent := AgentConfig{}
		if err = json.Unmarshal([]byte(supplied), &agent); err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("the configuration of the agent is not json: %v", err)
			return response
		}
		sample := "YmRhZWMyNzgtYjA3Ny00YTYwLWJiOTgtNDgyOTY3NzRiZTk55+6GlUoN2rVpeXWuGH8zbhq91ggbx4jSr8d7YDgI4JuZMmakeO/FWYjfq1DtBaBR3W8/4Sof39X+LAxlbmCbdUKEC6T/TUR1JU09nHAZZKp/ijSXwRyOVvWX43rV1WVFQrU/VHcLXdjSN4lmh/HZPLeXXjQaqzFdPpiZNUzKJBE="
		for _, method := range []string{"GET", "POST"} {
			messages := agent.GET.AgentMessage
			if method == "POST" {
				messages = agent.POST.AgentMessage
			}
			for _, message := range messages {
				answer := sample
				switch locationOf(message) {
				case "query":
					for _, block := range message.QueryParameters {
						if block.Value == "message" {
							answer = fmt.Sprintf("?%s=%s", block.Name, answer)
						}
					}
				case "cookie":
					for _, block := range message.Cookies {
						if block.Value == "message" {
							answer = fmt.Sprintf("; %s=%s", block.Name, answer)
						}
					}
				}
				response.Message += fmt.Sprintf("%s %s%s\n", method, message.URI, answer)
			}
		}
		return response
	},
	OnContainerStartFunction: func(ctx context.Context, message sharedStructs.ContainerOnStartMessage) sharedStructs.ContainerOnStartMessageResponse {
		response := sharedStructs.ContainerOnStartMessageResponse{}
		logging.LogInfo("called onStart function", "operation", message.OperationName)
		response.RestartInternalServer = true
		return response
	},
}

var dynamichttpc2parameters = []c2structs.C2Parameter{
	{
		Name:          "raw_c2_config",
		Description:   "The configuration of the agent in JSON",
		DefaultValue:  defaultAgentConfigValue(),
		ParameterType: c2structs.C2_PARAMETER_TYPE_STRING,
		Required:      false,
	},
	{
		Name:          "AESPSK",
		Description:   "Encryption Type",
		DefaultValue:  "aes256_hmac",
		ParameterType: c2structs.C2_PARAMETER_TYPE_CHOOSE_ONE,
		Required:      false,
		IsCryptoType:  true,
		Choices: []string{
			"aes256_hmac",
			"none",
		},
	},
	{
		Name:          "encrypted_exchange_check",
		Description:   "Perform Key Exchange",
		DefaultValue:  true,
		ParameterType: c2structs.C2_PARAMETER_TYPE_BOOLEAN,
		Required:      false,
	},
	{
		Name:          "callback_jitter",
		Description:   "Callback Jitter in percent",
		DefaultValue:  23,
		ParameterType: c2structs.C2_PARAMETER_TYPE_NUMBER,
		Required:      false,
		VerifierRegex: "^[0-9]+$",
	},
	{
		Name:          "callback_interval",
		Description:   "Seconds of sleep between messages",
		DefaultValue:  10,
		ParameterType: c2structs.C2_PARAMETER_TYPE_NUMBER,
		Required:      false,
		VerifierRegex: "^[0-9]+$",
	},
	{
		Name:          "killdate",
		Description:   "Kill Date for the agent to stop running",
		DefaultValue:  365,
		ParameterType: c2structs.C2_PARAMETER_TYPE_DATE,
		Required:      false,
	},
}

// defaultAgentConfigValue is the configuration the profile ships with, as the
// default of the parameter that carries it.
func defaultAgentConfigValue() string {
	contents, err := defaultAgentConfig()
	if err != nil {
		return ""
	}
	return contents
}

// Initialize hands the profile to the framework of the estate.
func Initialize() {
	c2structs.AllC2Data.Get("mystro-dynamichttp").AddC2Definition(dynamichttpc2definition)
	c2structs.AllC2Data.Get("mystro-dynamichttp").AddParameters(dynamichttpc2parameters)
}
