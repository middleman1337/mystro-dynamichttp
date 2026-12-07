package main

import (
	c2functions "MyContainer/mystro-dynamichttp/c2functions"
	"github.com/middleman1337/mystro-container"
)

func main() {
	// load up the agent functions directory so all the init() functions execute
	c2functions.Initialize()
	// sync over definitions and listen
	MythicContainer.StartAndRunForever([]MythicContainer.MythicServices{
		MythicContainer.MythicServiceC2,
	})
}
