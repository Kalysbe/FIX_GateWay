// Package docs embeds the vendored Swagger UI and the KSE logos, so a service
// can serve its own Swagger without files on disk (the website API, siteapi).
package docs

import "embed"

//go:embed swagger/swagger-ui-bundle.js swagger/swagger-ui.css kse-favicon.png logo_KSE.png
var Assets embed.FS
