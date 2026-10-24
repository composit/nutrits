package oauth

import (
	"html/template"
	"net/http"
)

// authorizeView carries the fields rendered into the consent page.
type authorizeView struct {
	ClientName          string
	Scope               string
	Error               string
	ClientID            string
	RedirectURI         string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	RequestedScope      string
}

var consentTemplate = template.Must(template.New("consent").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><title>Authorize {{.ClientName}}</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>body{font-family:system-ui,sans-serif;max-width:24rem;margin:3rem auto;padding:0 1rem}
input{display:block;width:100%;padding:.5rem;margin:.5rem 0;box-sizing:border-box}
button{padding:.6rem 1rem;width:100%}.err{color:#b00}</style></head>
<body>
<h1>Authorize access</h1>
<p><strong>{{.ClientName}}</strong> is requesting access to log meals to your nutrits account (scope: <code>{{.Scope}}</code>).</p>
{{if .Error}}<p class="err">{{.Error}}</p>{{end}}
<form method="post" action="/oauth/authorize">
  <input type="email" name="email" placeholder="Email" autocomplete="username" required>
  <input type="password" name="password" placeholder="Password" autocomplete="current-password" required>
  <input type="hidden" name="client_id" value="{{.ClientID}}">
  <input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
  <input type="hidden" name="state" value="{{.State}}">
  <input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
  <input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}">
  <input type="hidden" name="scope" value="{{.RequestedScope}}">
  <button type="submit">Approve</button>
</form>
</body></html>`))

func renderConsent(w http.ResponseWriter, status int, v authorizeView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = consentTemplate.Execute(w, v)
}
