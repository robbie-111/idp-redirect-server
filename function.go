package function

import (
	"net/http"
	"net/url"
	"sort"

	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
)

// entryPoint is the Functions Framework HTTP entry point (--entry-point).
const entryPoint = "idp-redirect-server"

const maxBodyBytes = 64 << 10

// router is built once by newRouter and reused read-only.
var router http.Handler

func init() {
	router = newRouter()
	registerCloudFunctions()
}

// newRouter builds the ServeMux that routes Gen2 sub-URIs.
func newRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/apple-auth-redirect", AppleAuthRedirect)
	mux.HandleFunc("/apple-auth-login", AppleLoginPage)
	mux.HandleFunc("/google-auth-login", GoogleLoginPage)
	return mux
}

// registerCloudFunctions registers the HTTP entry point with the Functions Framework.
func registerCloudFunctions() {
	functions.HTTP(entryPoint, RedirectServer)
}

// RedirectServer is the idp-redirect-server HTTP entry point.
// Unregistered paths return 404.
func RedirectServer(w http.ResponseWriter, r *http.Request) {
	router.ServeHTTP(w, r)
}

// fieldNames returns the sorted names of the fields present in values.
// Only names are logged so that tokens and personal data never reach the logs.
func fieldNames(values url.Values) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
