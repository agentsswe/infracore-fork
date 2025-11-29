// Package handler provides HTTP request handlers for the Infracore API.
//
// @title           Infracore API
// @version         0.1.0
// @description     Infracore is a region-scoped control plane. All requests must include a host
// @description     whose leading subdomain matches a valid region slug (for example us1.api.infrado.com).
// @description     Endpoints under /v1 are documented below, along with their request and response payloads.
//
// @contact.name    Infrado Support
// @contact.url     https://infrado.com/support
// @contact.email   support@infrado.com
//
// @license.name    Proprietary
// @license.url     https://infrado.com/terms
//
// @BasePath        /v1
//
// @securityDefinitions.apikey BearerAuth
// @in                         header
// @name                       Authorization
// @description                JWT token in format: Bearer {token}
//
// @tag.name        Auth
// @tag.description Authentication endpoints for user registration and login
//
// @tag.name        User
// @tag.description User profile management endpoints
//
// @tag.name        Workspaces
// @tag.description Workspace management endpoints
//
// @tag.name        Clusters
// @tag.description Kubernetes cluster lifecycle management
//
// @tag.name        Plans
// @tag.description Cluster plan listing (CPU, RAM, storage configurations)
//
// @tag.name        Versions
// @tag.description Kubernetes version listing
//
// @tag.name        Regions
// @tag.description Region listing endpoints
package handler
