// Command backend is an app that gets its data from a separate server
// (see server/server.go), with net/http, and shows it in a table that
// updates when the data on the server changes. The same code runs on
// desktop, mobile and web.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
)

// serverURL is where the server is. Set it to the address of your server;
// an app on the web can get it from a request to a server on another
// origin because the server allows that with CORS.
const serverURL = "http://localhost:8090/api/people"

// Person is a row of the data. The server has the same type.
type Person struct {
	Name  string
	Team  string
	Score int
}

// Data is what the server sends.
type Data struct {
	Version int64
	People  []Person
}

func main() {
	var data Data
	b := core.NewBody("Backend")
	status := core.NewText(b).SetText("Connecting to " + serverURL)
	table := core.NewTable(b).SetSlice(&data.People)
	table.SetReadOnly(true)

	b.OnShow(func(e events.Event) {
		// Ask the server for new data every second, in a goroutine,
		// and update the widgets when it has changed.
		go func() {
			for {
				next, err := fetch(data.Version)
				b.AsyncLock()
				switch {
				case err != nil:
					status.SetText("Error: " + err.Error()).Update()
				case next != nil:
					data = *next
					table.SetSlice(&data.People).Update()
					status.SetText("Updated at " + time.Now().Format(time.TimeOnly)).Update()
				case strings.HasPrefix(status.Text, "Error"): // connected again
					status.SetText("Up to date").Update()
				}
				b.AsyncUnlock()
				time.Sleep(time.Second)
			}
		}()
	})
	b.RunMainWindow()
}

// fetch gets the data from the server. It returns nil if the data
// has not changed since the given version.
func fetch(version int64) (*Data, error) {
	resp, err := http.Get(fmt.Sprintf("%s?since=%d", serverURL, version))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		return nil, nil
	case http.StatusOK:
		data := &Data{}
		return data, json.NewDecoder(resp.Body).Decode(data)
	}
	return nil, fmt.Errorf("server: %s", resp.Status)
}
