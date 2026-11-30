package services

import (
	"net/http"

	"github.com/cheqd/did-resolver/types"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"
)

func CustomHTTPErrorHandler(err error, c echo.Context) {
	if err == nil {
		return
	}
	identityError := generateIdentityError(err)
	if identityError.Code == http.StatusInternalServerError {
		log.Error().Err(identityError.Internal)
	} else {
		log.Warn().Err(identityError.Internal)
	}
	// The error body is always JSON, so the header says so when the client asked for a media type the resolver does not
	// produce itself (for example text/plain, or a resource's own type such as application/statuslist+jwt). The body's
	// resolution metadata keeps the requested type, as before.
	header := identityError.ContentType
	if !header.IsSupported() {
		header = types.JSON
	}
	c.Response().Header().Set(echo.HeaderContentType, string(header))
	err = c.JSONPretty(identityError.Code, identityError.DisplayMessage(), "  ")
	if err != nil {
		log.Error().Err(err)
	}
}

func generateIdentityError(err error) *types.IdentityError {
	identityError, ok := err.(*types.IdentityError)
	if ok {
		return identityError
	}
	he, ok := err.(*echo.HTTPError)
	if !ok || he.Code != http.StatusNotFound {
		return types.NewInternalError("", types.JSON, err, false)
	}
	return types.NewInvalidDidUrlError("", types.JSON, err, true)
}
