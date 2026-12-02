package endpoints

import "net/http"

// swaggerPage loads Swagger UI from a CDN and points it at the spec.
//
// The version is fixed and the browser checks the files against the integrity
// hashes, so a hacked CDN or package can't run code on our site. A new version
// needs new hashes: openssl dgst -sha384 -binary FILE | openssl base64 -A
const swaggerPage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Smulpad API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.36.0/swagger-ui.css"
    integrity="sha384-z/AtSaOHGn5MJ5auAHXUypohywlIWLBZo1jeGmhdpVIbCnFhxAH92cwdV41oyINc" crossorigin="anonymous">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5.36.0/swagger-ui-bundle.js"
    integrity="sha384-fUpRgC19yPykTqzdrUbdAg8NTiu16NEKf9U12J+IJWCg8/1mEI8f2+PEIz60Wyd+" crossorigin="anonymous"></script>
  <script>SwaggerUIBundle({ url: "/docs/openapi.yaml", dom_id: "#swagger-ui" });</script>
</body>
</html>`

// Docs handles GET /docs: the Swagger UI page.
func Docs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(swaggerPage))
}

// OpenAPISpec handles GET /docs/openapi.yaml: the OpenAPI spec itself.
func OpenAPISpec(spec []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(spec)
	}
}
