//go:build unit

package request

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	didTypes "github.com/cheqd/cheqd-node/api/v2/cheqd/did/v2"
	resourceTypes "github.com/cheqd/cheqd-node/api/v2/cheqd/resource/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/timestamppb"

	didDocServices "github.com/cheqd/did-resolver/services/diddoc"
	resourceServices "github.com/cheqd/did-resolver/services/resource"
	testconstants "github.com/cheqd/did-resolver/tests/constants"
	utils "github.com/cheqd/did-resolver/tests/unit"
	"github.com/cheqd/did-resolver/types"
)

// Clients such as Credo ask for a Token Status List with `Accept: application/statuslist+jwt`. The resolver serves the
// resource with that media type, so it must also accept a request that names it.
var _ = Describe("Accept header naming the resource's own media type", func() {
	const statusListId = "4e0f3d6e-3f0a-4a49-9c43-0d4c1c6b0101"

	statusListJwt := []byte("eyJhbGciOiJFUzI1NiIsInR5cCI6InN0YXR1c2xpc3Qrand0In0.eyJzdWIiOiJ4In0.c2ln")
	statusList := func() resourceTypes.ResourceWithMetadata {
		return resourceTypes.ResourceWithMetadata{
			Resource: &resourceTypes.Resource{Data: statusListJwt},
			Metadata: &resourceTypes.Metadata{
				CollectionId: testconstants.ValidIdentifier,
				Id:           statusListId,
				Name:         "revocation-list",
				ResourceType: types.ResourceTypeTokenStatusList,
				MediaType:    "text/plain; charset=utf-8",
				Version:      "1",
				Created:      timestamppb.New(utils.MustParseDate("2026-11-29T17:53:15Z")),
			},
		}
	}
	ledger := utils.NewMockLedgerService(
		&testconstants.ValidDIDDoc,
		[]*didTypes.Metadata{&testconstants.ValidMetadata},
		append([]resourceTypes.ResourceWithMetadata{statusList()}, testconstants.ValidResource...),
	)
	// The DID URL query path sorts the collection by creation time, so it gets a ledger holding the status list only.
	queryLedger := utils.NewMockLedgerService(
		&testconstants.ValidDIDDoc,
		[]*didTypes.Metadata{&testconstants.ValidMetadata},
		[]resourceTypes.ResourceWithMetadata{statusList()},
	)

	dataUrl := func(resourceId string) string {
		return fmt.Sprintf("/1.0/identifiers/%s/resources/%s", testconstants.ExistentDid, resourceId)
	}
	queryUrl := func(resourceId string) string {
		return fmt.Sprintf("/1.0/identifiers/%s?resourceId=%s", testconstants.ExistentDid, resourceId)
	}
	request := func(url string, accept string) (*httptest.ResponseRecorder, error) {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("Accept", accept)
		if req.URL.RawQuery != "" {
			context, rec := utils.SetupEmptyContext(req, types.ContentType(accept), queryLedger)
			return rec, didDocServices.DidDocEchoHandler(context)
		}
		context, rec := utils.SetupEmptyContext(req, types.ContentType(accept), ledger)
		return rec, resourceServices.ResourceDataEchoHandler(context)
	}

	DescribeTable("serves the resource when the client asks for exactly its media type",
		func(url string, accept string) {
			rec, err := request(url, accept)
			Expect(err).To(BeNil())
			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(rec.Header().Get("Content-Type")).To(Equal(string(types.StatusListJWT)))
			Expect(rec.Body.Bytes()).To(Equal(statusListJwt))
		},
		Entry("resource data route", dataUrl(statusListId), "application/statuslist+jwt"),
		Entry("resource data route, with a parameter and in another case", dataUrl(statusListId), "Application/StatusList+JWT; q=1"),
		Entry("DID URL with resourceId", queryUrl(statusListId), "application/statuslist+jwt"),
		Entry("first choice of several", dataUrl(statusListId), "application/statuslist+jwt, application/json;q=0.5"),
	)

	DescribeTable("still answers 406 for a media type the resource does not have",
		func(url string, accept string) {
			_, err := request(url, accept)
			Expect(err).NotTo(BeNil())
			identityError, ok := err.(*types.IdentityError)
			Expect(ok).To(BeTrue())
			Expect(identityError.Code).To(Equal(http.StatusNotAcceptable))
			Expect(identityError.ContentType).To(Equal(types.JSON))
		},
		Entry("a CWT status list requested for a JWT", dataUrl(statusListId), "application/statuslist+cwt"),
		Entry("the ledger's sniffed media type, which the resolver does not serve", dataUrl(statusListId), "text/plain"),
		Entry("a status list media type for a JSON resource", dataUrl(testconstants.ExistentResourceId), "application/statuslist+jwt"),
		Entry("DID URL with resourceId, wrong media type", queryUrl(statusListId), "application/statuslist+cwt"),
	)

	It("keeps refusing a non-resolution media type for a DID document", func() {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/1.0/identifiers/%s", testconstants.ExistentDid), nil)
		req.Header.Set("Accept", string(types.StatusListJWT))
		context, _ := utils.SetupEmptyContext(req, types.StatusListJWT, ledger)
		err := didDocServices.DidDocEchoHandler(context)
		Expect(err).NotTo(BeNil())
		Expect(err.(*types.IdentityError).Code).To(Equal(http.StatusNotAcceptable))
	})
})
