# Backend Example

An app that gets its data from a separate server, which keeps private data private: the [server](server/server.go) reads a CSV file ([people.csv](server/people.csv)) and sends only its public columns as JSON, and the [app](backend.go) fetches that with `net/http` and shows it in a table. When the file changes, the table updates within a second: the app asks the server every second, with the version of the data that it has, and the server only sends the data again when the file has been modified.

The same app runs on desktop, mobile and the web. On the web, the app is a set of static files that you can serve from any static site host (such as GitHub Pages), while the server runs wherever the private data is. The server allows requests from apps on other origins with [CORS](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/CORS) (the `Access-Control-Allow-Origin` header); set it to the origin of your app to only allow your app.

Run the server in one terminal:

```sh
cd server
go run .
```

Then run the app in another, on desktop:

```sh
go run .
```

or on the web (http://localhost:8080):

```sh
core run js
```

Then edit `server/people.csv` and see the table update.

To use your own server, change `serverURL` in [backend.go](backend.go).
