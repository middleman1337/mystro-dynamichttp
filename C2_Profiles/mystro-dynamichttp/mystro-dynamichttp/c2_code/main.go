package main

import (
	"github.com/middleman1337/mystro-container/logging"
	"mythicDynamicHTTP/webserver"
	"os"
)

func main() {
	loaded, err := webserver.LoadConfig(webserver.ConfigPath())
	if err != nil {
		logging.LogError(err, "[-] the profile could not read its configuration")
		os.Exit(1)
	}
	for index, instance := range loaded.Instances {
		logging.LogInfo("[+] the profile starts an instance", "instance", index+1, "port", instance.Port)
		go func(current webserver.InstanceConfig) {
			if err := webserver.Start(current); err != nil {
				logging.LogFatalError(err, "[-] the profile could not serve")
			}
		}(instance)
	}
	forever := make(chan bool)
	<-forever
}
