// Command server is the backend of the backend example: it reads a private
// CSV file and serves a public view of it as JSON, leaving out the private
// columns (email and phone), so they never leave the server.
package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// Person is a row of the public view. The app has the same type.
type Person struct {
	Name  string
	Team  string
	Score int
}

// Data is what the server sends: the rows and the version of the file
// they come from (its modification time in milliseconds, which, unlike
// nanoseconds, fits in a JavaScript number), which the app uses to ask
// only for changes.
type Data struct {
	Version int64
	People  []Person
}

var (
	file = flag.String("file", "people.csv", "the private CSV file")
	addr = flag.String("addr", "localhost:8090", "the address to serve on")

	mu      sync.Mutex
	current Data
)

func main() {
	flag.Parse()
	http.HandleFunc("/api/people", servePeople)
	log.Printf("serving %s on http://%s/api/people", *file, *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

// servePeople sends the public view of the file. A request with
// ?since=version gets 304 Not Modified if the file has not changed since.
func servePeople(w http.ResponseWriter, r *http.Request) {
	// The app is served from another origin (a static site host, or
	// core run), so the browser needs CORS permission to read the response.
	// Use your app's origin instead of * to only allow your app.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	data, err := load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if r.URL.Query().Get("since") == strconv.FormatInt(data.Version, 10) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

// load returns the public view of the file, reading it again only when
// its modification time has changed.
func load() (Data, error) {
	mu.Lock()
	defer mu.Unlock()
	st, err := os.Stat(*file)
	if err != nil {
		return Data{}, err
	}
	version := st.ModTime().UnixMilli()
	if version == current.Version {
		return current, nil
	}
	f, err := os.Open(*file)
	if err != nil {
		return Data{}, err
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return Data{}, err
	}
	data := Data{Version: version}
	for i, rec := range records {
		if i == 0 {
			continue // the header: name,email,phone,team,score
		}
		score, _ := strconv.Atoi(rec[4])
		// only the public columns: email (1) and phone (2) are left out
		data.People = append(data.People, Person{Name: rec[0], Team: rec[3], Score: score})
	}
	current = data
	log.Printf("read %d rows from %s (modified %s)", len(data.People), *file, st.ModTime().Format(time.TimeOnly))
	return data, nil
}
