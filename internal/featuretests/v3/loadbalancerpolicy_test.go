// Copyright Project Contour Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v3

import (
	"testing"
	"time"

	envoy_config_cluster_v3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	envoy_config_core_v3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	envoy_config_route_v3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	envoy_lb_policy_client_side_weighted_round_robin_v3 "github.com/envoyproxy/go-control-plane/envoy/extensions/load_balancing_policies/client_side_weighted_round_robin/v3"
	envoy_lb_policy_common_v3 "github.com/envoyproxy/go-control-plane/envoy/extensions/load_balancing_policies/common/v3"
	envoy_lb_policy_round_robin_v3 "github.com/envoyproxy/go-control-plane/envoy/extensions/load_balancing_policies/round_robin/v3"
	envoy_service_discovery_v3 "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	envoy_type_v3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
	core_v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	contour_v1 "github.com/projectcontour/contour/apis/projectcontour/v1"
	envoy_v3 "github.com/projectcontour/contour/internal/envoy/v3"
	"github.com/projectcontour/contour/internal/fixture"
	"github.com/projectcontour/contour/internal/protobuf"
)

// Session affinity is only available in httpproxy.
func TestLoadBalancerPolicySessionAffinity(t *testing.T) {
	rh, c, done := setup(t)
	defer done()

	envoyConfigSource := envoy_v3.NewEnvoyGen(envoy_v3.EnvoyGenOpt{
		XDSClusterName: envoy_v3.DefaultXDSClusterName,
	}).GetConfigSource()

	s1 := fixture.NewService("app").WithPorts(
		core_v1.ServicePort{Port: 80, TargetPort: intstr.FromInt(8080)},
		core_v1.ServicePort{Port: 8080, TargetPort: intstr.FromInt(8080)})
	rh.OnAdd(s1)

	// simple single service
	proxy1 := fixture.NewProxy("simple").
		WithFQDN("www.example.com").
		WithSpec(contour_v1.HTTPProxySpec{
			Routes: []contour_v1.Route{{
				Conditions: matchconditions(prefixMatchCondition("/cart")),
				LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
					Strategy: "Cookie",
				},
				Services: []contour_v1.Service{{
					Name: s1.Name,
					Port: 80,
				}},
			}},
		})
	rh.OnAdd(proxy1)

	c.Request(clusterType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			DefaultCluster(&envoy_config_cluster_v3.Cluster{
				Name:                 s1.Namespace + "/" + s1.Name + "/80/e4f81994fe",
				ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
				AltStatName:          s1.Namespace + "_" + s1.Name + "_80",
				EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
					EdsConfig:   envoyConfigSource,
					ServiceName: s1.Namespace + "/" + s1.Name,
				},
				LbPolicy: envoy_config_cluster_v3.Cluster_RING_HASH,
			}),
		),
		TypeUrl: clusterType,
	})

	c.Request(routeType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			envoy_v3.RouteConfiguration("ingress_http",
				envoy_v3.VirtualHost("www.example.com",
					&envoy_config_route_v3.Route{
						Match:  routePrefix("/cart"),
						Action: withSessionAffinity(routeCluster("default/app/80/e4f81994fe")),
					},
				),
			),
		),
		TypeUrl: routeType,
	})

	// two backends
	rh.OnUpdate(
		proxy1,
		fixture.NewProxy("simple").
			WithFQDN("www.example.com").
			WithSpec(contour_v1.HTTPProxySpec{
				Routes: []contour_v1.Route{{
					Conditions: matchconditions(prefixMatchCondition("/cart")),
					LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
						Strategy: "Cookie",
					},
					Services: []contour_v1.Service{{
						Name: s1.Name,
						Port: 80,
					}, {
						Name: s1.Name,
						Port: 8080,
					}},
				}},
			}),
	)

	c.Request(clusterType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			DefaultCluster(&envoy_config_cluster_v3.Cluster{
				Name:                 s1.Namespace + "/" + s1.Name + "/80/e4f81994fe",
				ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
				AltStatName:          s1.Namespace + "_" + s1.Name + "_80",
				EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
					EdsConfig:   envoyConfigSource,
					ServiceName: s1.Namespace + "/" + s1.Name,
				},
				LbPolicy: envoy_config_cluster_v3.Cluster_RING_HASH,
			}),
			DefaultCluster(&envoy_config_cluster_v3.Cluster{
				Name:                 s1.Namespace + "/" + s1.Name + "/8080/e4f81994fe",
				ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
				AltStatName:          s1.Namespace + "_" + s1.Name + "_8080",
				EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
					EdsConfig:   envoyConfigSource,
					ServiceName: s1.Namespace + "/" + s1.Name,
				},
				LbPolicy: envoy_config_cluster_v3.Cluster_RING_HASH,
			}),
		),
		TypeUrl: clusterType,
	})

	c.Request(routeType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			envoy_v3.RouteConfiguration("ingress_http",
				envoy_v3.VirtualHost("www.example.com",
					&envoy_config_route_v3.Route{
						Match: routePrefix("/cart"),
						Action: withSessionAffinity(
							routeWeightedCluster(
								weightedCluster{"default/app/80/e4f81994fe", 1},
								weightedCluster{"default/app/8080/e4f81994fe", 1},
							),
						),
					},
				),
			),
		),
		TypeUrl: routeType,
	})
}

// Request hash load balancing is only available in httpproxy.
func TestLoadBalancerPolicyRequestHashHeader(t *testing.T) {
	rh, c, done := setup(t)
	defer done()

	envoyConfigSource := envoy_v3.NewEnvoyGen(envoy_v3.EnvoyGenOpt{
		XDSClusterName: envoy_v3.DefaultXDSClusterName,
	}).GetConfigSource()

	s1 := fixture.NewService("app").WithPorts(
		core_v1.ServicePort{Port: 80, TargetPort: intstr.FromInt(8080)},
		core_v1.ServicePort{Port: 8080, TargetPort: intstr.FromInt(8080)})
	rh.OnAdd(s1)

	proxy1 := fixture.NewProxy("simple").
		WithFQDN("www.example.com").
		WithSpec(contour_v1.HTTPProxySpec{
			Routes: []contour_v1.Route{{
				Conditions: matchconditions(prefixMatchCondition("/cart")),
				LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
					Strategy: "RequestHash",
					RequestHashPolicies: []contour_v1.RequestHashPolicy{
						{
							Terminal: true,
							HeaderHashOptions: &contour_v1.HeaderHashOptions{
								HeaderName: "X-Some-Header",
							},
						},
						{
							HeaderHashOptions: &contour_v1.HeaderHashOptions{
								HeaderName: "X-Some-Other-Header",
							},
						},
					},
				},
				Services: []contour_v1.Service{{
					Name: s1.Name,
					Port: 80,
				}},
			}},
		})
	rh.OnAdd(proxy1)

	c.Request(clusterType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			DefaultCluster(&envoy_config_cluster_v3.Cluster{
				Name:                 s1.Namespace + "/" + s1.Name + "/80/1a2ffc1fef",
				ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
				AltStatName:          s1.Namespace + "_" + s1.Name + "_80",
				EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
					EdsConfig:   envoyConfigSource,
					ServiceName: s1.Namespace + "/" + s1.Name,
				},
				LbPolicy: envoy_config_cluster_v3.Cluster_RING_HASH,
			}),
		),
		TypeUrl: clusterType,
	})

	c.Request(routeType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			envoy_v3.RouteConfiguration("ingress_http",
				envoy_v3.VirtualHost("www.example.com",
					&envoy_config_route_v3.Route{
						Match: routePrefix("/cart"),
						Action: withRequestHashPolicySpecifiers(
							routeCluster("default/app/80/1a2ffc1fef"),
							hashPolicySpecifier{headerName: "X-Some-Header", terminal: true},
							hashPolicySpecifier{headerName: "X-Some-Other-Header"},
						),
					},
				),
			),
		),
		TypeUrl: routeType,
	})
}

func TestLoadBalancerPolicyRequestHashSourceIP(t *testing.T) {
	rh, c, done := setup(t)
	defer done()

	envoyConfigSource := envoy_v3.NewEnvoyGen(envoy_v3.EnvoyGenOpt{
		XDSClusterName: envoy_v3.DefaultXDSClusterName,
	}).GetConfigSource()

	s1 := fixture.NewService("app").WithPorts(
		core_v1.ServicePort{Port: 80, TargetPort: intstr.FromInt(8080)},
		core_v1.ServicePort{Port: 8080, TargetPort: intstr.FromInt(8080)})
	rh.OnAdd(s1)

	proxy1 := fixture.NewProxy("simple").
		WithFQDN("www.example.com").
		WithSpec(contour_v1.HTTPProxySpec{
			Routes: []contour_v1.Route{{
				Conditions: matchconditions(prefixMatchCondition("/cart")),
				LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
					Strategy: "RequestHash",
					RequestHashPolicies: []contour_v1.RequestHashPolicy{
						{
							HeaderHashOptions: &contour_v1.HeaderHashOptions{
								HeaderName: "X-Some-Header",
							},
						},
						{
							HashSourceIP: true,
						},
					},
				},
				Services: []contour_v1.Service{{
					Name: s1.Name,
					Port: 80,
				}},
			}},
		})
	rh.OnAdd(proxy1)

	c.Request(clusterType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			DefaultCluster(&envoy_config_cluster_v3.Cluster{
				Name:                 s1.Namespace + "/" + s1.Name + "/80/1a2ffc1fef",
				ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
				AltStatName:          s1.Namespace + "_" + s1.Name + "_80",
				EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
					EdsConfig:   envoyConfigSource,
					ServiceName: s1.Namespace + "/" + s1.Name,
				},
				LbPolicy: envoy_config_cluster_v3.Cluster_RING_HASH,
			}),
		),
		TypeUrl: clusterType,
	})

	c.Request(routeType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			envoy_v3.RouteConfiguration("ingress_http",
				envoy_v3.VirtualHost("www.example.com",
					&envoy_config_route_v3.Route{
						Match: routePrefix("/cart"),
						Action: withRequestHashPolicySpecifiers(
							routeCluster("default/app/80/1a2ffc1fef"),
							hashPolicySpecifier{headerName: "X-Some-Header"},
							hashPolicySpecifier{hashSourceIP: true},
						),
					},
				),
			),
		),
		TypeUrl: routeType,
	})
}

func TestLoadBalancerPolicyRequestHashQueryParameter(t *testing.T) {
	rh, c, done := setup(t)
	defer done()

	envoyConfigSource := envoy_v3.NewEnvoyGen(envoy_v3.EnvoyGenOpt{
		XDSClusterName: envoy_v3.DefaultXDSClusterName,
	}).GetConfigSource()

	s1 := fixture.NewService("app").WithPorts(
		core_v1.ServicePort{Port: 80, TargetPort: intstr.FromInt(8080)},
		core_v1.ServicePort{Port: 8080, TargetPort: intstr.FromInt(8080)})
	rh.OnAdd(s1)

	proxy1 := fixture.NewProxy("simple").
		WithFQDN("www.example.com").
		WithSpec(contour_v1.HTTPProxySpec{
			Routes: []contour_v1.Route{{
				Conditions: matchconditions(prefixMatchCondition("/cart")),
				LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
					Strategy: "RequestHash",
					RequestHashPolicies: []contour_v1.RequestHashPolicy{
						{
							Terminal: true,
							QueryParameterHashOptions: &contour_v1.QueryParameterHashOptions{
								ParameterName: "something",
							},
						},
						{
							QueryParameterHashOptions: &contour_v1.QueryParameterHashOptions{
								ParameterName: "other",
							},
						},
					},
				},
				Services: []contour_v1.Service{{
					Name: s1.Name,
					Port: 80,
				}},
			}},
		})
	rh.OnAdd(proxy1)

	c.Request(clusterType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			DefaultCluster(&envoy_config_cluster_v3.Cluster{
				Name:                 s1.Namespace + "/" + s1.Name + "/80/1a2ffc1fef",
				ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
				AltStatName:          s1.Namespace + "_" + s1.Name + "_80",
				EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
					EdsConfig:   envoyConfigSource,
					ServiceName: s1.Namespace + "/" + s1.Name,
				},
				LbPolicy: envoy_config_cluster_v3.Cluster_RING_HASH,
			}),
		),
		TypeUrl: clusterType,
	})

	c.Request(routeType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			envoy_v3.RouteConfiguration("ingress_http",
				envoy_v3.VirtualHost("www.example.com",
					&envoy_config_route_v3.Route{
						Match: routePrefix("/cart"),
						Action: withRequestHashPolicySpecifiers(
							routeCluster("default/app/80/1a2ffc1fef"),
							hashPolicySpecifier{parameterName: "something", terminal: true},
							hashPolicySpecifier{parameterName: "other"},
						),
					},
				),
			),
		),
		TypeUrl: routeType,
	})
}

func TestLoadBalancerPolicyClientSideWeightedRoundRobin(t *testing.T) {
	rh, c, done := setup(t)
	defer done()

	envoyConfigSource := envoy_v3.NewEnvoyGen(envoy_v3.EnvoyGenOpt{
		XDSClusterName: envoy_v3.DefaultXDSClusterName,
	}).GetConfigSource()

	s1 := fixture.NewService("app").WithPorts(core_v1.ServicePort{Port: 80, TargetPort: intstr.FromInt(8080)})
	rh.OnAdd(s1)

	// Two routes to the same service with different settings must get
	// separate clusters. The second route also uses slow start.
	proxy := fixture.NewProxy("cswrr").
		WithFQDN("www.example.com").
		WithSpec(contour_v1.HTTPProxySpec{
			Routes: []contour_v1.Route{{
				Conditions: matchconditions(prefixMatchCondition("/a")),
				LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
					Strategy: "ClientSideWeightedRoundRobin",
					ClientSideWeightedRoundRobinPolicy: &contour_v1.LoadBalancerPolicyClientSideWeightedRoundRobinPolicy{
						BlackoutPeriod:                     "1s",
						ErrorUtilizationPenalty:            "1.5",
						MetricNamesForComputingUtilization: []string{"cpu_utilization"},
						OOB:                                &contour_v1.ClientSideWeightedRoundRobinOOBPolicy{ReportingPeriod: "5s"},
					},
				},
				Services: []contour_v1.Service{{Name: s1.Name, Port: 80}},
			}, {
				Conditions: matchconditions(prefixMatchCondition("/b")),
				LoadBalancerPolicy: &contour_v1.LoadBalancerPolicy{
					Strategy: "ClientSideWeightedRoundRobin",
					ClientSideWeightedRoundRobinPolicy: &contour_v1.LoadBalancerPolicyClientSideWeightedRoundRobinPolicy{
						BlackoutPeriod: "1m",
					},
				},
				Services: []contour_v1.Service{{
					Name:            s1.Name,
					Port:            80,
					SlowStartPolicy: &contour_v1.SlowStartPolicy{Window: "10s", Aggression: "1.0", MinimumWeightPercent: 10},
				}},
			}},
		})
	rh.OnAdd(proxy)

	cswrrCluster := func(name string, cfg *envoy_lb_policy_client_side_weighted_round_robin_v3.ClientSideWeightedRoundRobin) *envoy_config_cluster_v3.Cluster {
		return DefaultCluster(&envoy_config_cluster_v3.Cluster{
			Name:                 name,
			ClusterDiscoveryType: envoy_v3.ClusterDiscoveryType(envoy_config_cluster_v3.Cluster_EDS),
			AltStatName:          s1.Namespace + "_" + s1.Name + "_80",
			EdsClusterConfig: &envoy_config_cluster_v3.Cluster_EdsClusterConfig{
				EdsConfig:   envoyConfigSource,
				ServiceName: s1.Namespace + "/" + s1.Name,
			},
			LoadBalancingPolicy: &envoy_config_cluster_v3.LoadBalancingPolicy{
				Policies: []*envoy_config_cluster_v3.LoadBalancingPolicy_Policy{{
					TypedExtensionConfig: &envoy_config_core_v3.TypedExtensionConfig{
						Name:        "envoy.load_balancing_policies.client_side_weighted_round_robin",
						TypedConfig: protobuf.MustMarshalAny(cfg),
					},
				}, {
					TypedExtensionConfig: &envoy_config_core_v3.TypedExtensionConfig{
						Name:        "envoy.load_balancing_policies.round_robin",
						TypedConfig: protobuf.MustMarshalAny(&envoy_lb_policy_round_robin_v3.RoundRobin{}),
					},
				}},
			},
		})
	}

	c.Request(clusterType).Equals(&envoy_service_discovery_v3.DiscoveryResponse{
		Resources: resources(t,
			cswrrCluster(s1.Namespace+"/"+s1.Name+"/80/c69d058975", &envoy_lb_policy_client_side_weighted_round_robin_v3.ClientSideWeightedRoundRobin{
				EnableOobLoadReport:                wrapperspb.Bool(true),
				OobReportingPeriod:                 durationpb.New(5 * time.Second),
				BlackoutPeriod:                     durationpb.New(time.Second),
				ErrorUtilizationPenalty:            wrapperspb.Float(1.5),
				MetricNamesForComputingUtilization: []string{"cpu_utilization"},
			}),
			cswrrCluster(s1.Namespace+"/"+s1.Name+"/80/d766a2fa7b", &envoy_lb_policy_client_side_weighted_round_robin_v3.ClientSideWeightedRoundRobin{
				ErrorUtilizationPenalty: wrapperspb.Float(1.0),
				BlackoutPeriod:          durationpb.New(time.Minute),
				SlowStartConfig: &envoy_lb_policy_common_v3.SlowStartConfig{
					SlowStartWindow: durationpb.New(10 * time.Second),
					Aggression: &envoy_config_core_v3.RuntimeDouble{
						DefaultValue: 1.0,
						RuntimeKey:   "contour.slowstart.aggression",
					},
					MinWeightPercent: &envoy_type_v3.Percent{Value: 10},
				},
			}),
		),
		TypeUrl: clusterType,
	})
}
