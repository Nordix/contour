## Client-side weighted round robin load balancing

HTTPProxy routes and ExtensionServices support a new load balancing strategy, `ClientSideWeightedRoundRobin`.
Each upstream endpoint reports its own load in its responses, for example with the `endpoint-load-metrics: TEXT cpu_utilization=0.45, rps_fractional=120` header, and Envoy sends more requests to endpoints that report less load.
The new `clientSideWeightedRoundRobinPolicy` field configures the metrics used for utilization, the error penalty, the blackout, weight update and weight expiration periods, and optional out-of-band load reporting over gRPC.
The strategy can be combined with `slowStartPolicy`.
