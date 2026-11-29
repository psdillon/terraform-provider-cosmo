package subgraph_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/wundergraph/cosmo/connect-go/gen/proto/wg/cosmo/common"
	platformv1 "github.com/wundergraph/cosmo/connect-go/gen/proto/wg/cosmo/platform/v1"
	"github.com/wundergraph/cosmo/connect-go/gen/proto/wg/cosmo/platform/v1/platformv1connect"

	"github.com/wundergraph/cosmo/terraform-provider-cosmo/internal/acceptance"
	"github.com/wundergraph/cosmo/terraform-provider-cosmo/internal/api"
)

const (
	fakeSubgraphID       = "11111111-1111-4111-8111-111111111111"
	fakeSubgraphTargetID = "22222222-2222-4222-8222-222222222222"
)

// uuidPattern matches a Cosmo ID such as a subgraph's ID or target ID.
var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// subgraphsServer keeps subgraphs in memory and answers the calls cosmo_subgraph makes, the way
// Cosmo does. Calls it doesn't implement (such as GetNamespaceProposalConfig) fail with
// "unimplemented", which the provider treats as "proposals can't be checked" and carries on.
type subgraphsServer struct {
	platformv1connect.UnimplementedPlatformServiceHandler

	mu        sync.Mutex
	subgraphs map[string]*platformv1.Subgraph
}

func ok() *platformv1.Response {
	return &platformv1.Response{Code: common.EnumStatusCode_OK}
}

func notFound() *platformv1.Response {
	return &platformv1.Response{Code: common.EnumStatusCode_ERR_NOT_FOUND}
}

func subgraphKey(name, namespace string) string { return namespace + "/" + name }

func (s *subgraphsServer) CreateFederatedSubgraph(_ context.Context, req *connect.Request[platformv1.CreateFederatedSubgraphRequest]) (*connect.Response[platformv1.CreateFederatedSubgraphResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subgraphs[subgraphKey(req.Msg.Name, req.Msg.Namespace)] = &platformv1.Subgraph{
		Id:                   fakeSubgraphID,
		TargetId:             fakeSubgraphTargetID,
		Name:                 req.Msg.Name,
		Namespace:            req.Msg.Namespace,
		RoutingURL:           req.Msg.GetRoutingUrl(),
		Labels:               req.Msg.Labels,
		SubscriptionProtocol: api.GraphQLSubscriptionProtocolWS,
		WebsocketSubprotocol: api.GraphQLWebsocketSubprotocolDefault,
	}
	return connect.NewResponse(&platformv1.CreateFederatedSubgraphResponse{Response: ok()}), nil
}

func (s *subgraphsServer) GetSubgraphByName(_ context.Context, req *connect.Request[platformv1.GetSubgraphByNameRequest]) (*connect.Response[platformv1.GetSubgraphByNameResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subgraph, found := s.subgraphs[subgraphKey(req.Msg.Name, req.Msg.Namespace)]
	if !found {
		return connect.NewResponse(&platformv1.GetSubgraphByNameResponse{Response: notFound()}), nil
	}
	return connect.NewResponse(&platformv1.GetSubgraphByNameResponse{Response: ok(), Graph: subgraph}), nil
}

func (s *subgraphsServer) GetSubgraphById(_ context.Context, req *connect.Request[platformv1.GetSubgraphByIdRequest]) (*connect.Response[platformv1.GetSubgraphByIdResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, subgraph := range s.subgraphs {
		if subgraph.Id == req.Msg.Id {
			return connect.NewResponse(&platformv1.GetSubgraphByIdResponse{Response: ok(), Graph: subgraph}), nil
		}
	}
	return connect.NewResponse(&platformv1.GetSubgraphByIdResponse{Response: notFound()}), nil
}

// GetLatestSubgraphSDL answers OK with no schema, as Cosmo does for a subgraph nothing was published to.
func (s *subgraphsServer) GetLatestSubgraphSDL(_ context.Context, _ *connect.Request[platformv1.GetLatestSubgraphSDLRequest]) (*connect.Response[platformv1.GetLatestSubgraphSDLResponse], error) {
	return connect.NewResponse(&platformv1.GetLatestSubgraphSDLResponse{Response: ok()}), nil
}

func (s *subgraphsServer) UpdateSubgraph(_ context.Context, req *connect.Request[platformv1.UpdateSubgraphRequest]) (*connect.Response[platformv1.UpdateSubgraphResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subgraph, found := s.subgraphs[subgraphKey(req.Msg.Name, req.Msg.Namespace)]
	if !found {
		return connect.NewResponse(&platformv1.UpdateSubgraphResponse{Response: notFound()}), nil
	}
	if req.Msg.RoutingUrl != nil {
		subgraph.RoutingURL = req.Msg.GetRoutingUrl()
	}
	return connect.NewResponse(&platformv1.UpdateSubgraphResponse{Response: ok()}), nil
}

func (s *subgraphsServer) DeleteFederatedSubgraph(_ context.Context, req *connect.Request[platformv1.DeleteFederatedSubgraphRequest]) (*connect.Response[platformv1.DeleteFederatedSubgraphResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subgraphs, subgraphKey(req.Msg.SubgraphName, req.Msg.Namespace))
	return connect.NewResponse(&platformv1.DeleteFederatedSubgraphResponse{Response: ok()}), nil
}

func startSubgraphsServer(t *testing.T) string {
	t.Helper()
	path, handler := platformv1connect.NewPlatformServiceHandler(&subgraphsServer{subgraphs: map[string]*platformv1.Subgraph{}})
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return fmt.Sprintf(`
provider "cosmo" {
  api_url = %q
  api_key = "test-key"
}
`, server.URL)
}

func subgraphTargetIDConfig(provider, routingURL string) string {
	return provider + fmt.Sprintf(`
resource "cosmo_subgraph" "test" {
  name        = "products"
  namespace   = "dev"
  routing_url = %q
}

data "cosmo_subgraph" "test" {
  name      = cosmo_subgraph.test.name
  namespace = cosmo_subgraph.test.namespace
}
`, routingURL)
}

// TestSubgraphTargetID checks that cosmo_subgraph and its data source copy the target ID Cosmo
// returns, keep it when the subgraph is updated, and that the data source's id is the subgraph's ID.
func TestSubgraphTargetID(t *testing.T) {
	provider := startSubgraphsServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acceptance.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: subgraphTargetIDConfig(provider, "https://products.example.com"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("cosmo_subgraph.test", "id", fakeSubgraphID),
					resource.TestCheckResourceAttr("cosmo_subgraph.test", "target_id", fakeSubgraphTargetID),
					resource.TestCheckResourceAttr("data.cosmo_subgraph.test", "id", fakeSubgraphID),
					resource.TestCheckResourceAttr("data.cosmo_subgraph.test", "target_id", fakeSubgraphTargetID),
				),
			},
			{
				// An update keeps the target ID (it's read back from Cosmo, and the plan keeps the
				// value from state rather than showing it as "known after apply").
				Config: subgraphTargetIDConfig(provider, "https://products-v2.example.com"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("cosmo_subgraph.test", "routing_url", "https://products-v2.example.com"),
					resource.TestCheckResourceAttr("cosmo_subgraph.test", "target_id", fakeSubgraphTargetID),
				),
			},
			{
				// An import (which reads the subgraph by ID) gets the same target ID.
				ResourceName:      "cosmo_subgraph.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// testCheckTargetID checks that name's target_id looks like a Cosmo ID and isn't the same as its id.
func testCheckTargetID(name string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestMatchResourceAttr(name, "target_id", uuidPattern),
		func(s *terraform.State) error {
			rs, found := s.RootModule().Resources[name]
			if !found {
				return fmt.Errorf("%s not found in state", name)
			}
			if rs.Primary.Attributes["target_id"] == rs.Primary.Attributes["id"] {
				return fmt.Errorf("%s: target_id is the same as id (%s)", name, rs.Primary.Attributes["id"])
			}
			return nil
		},
	)
}
