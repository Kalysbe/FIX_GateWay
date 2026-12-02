package realtime

import "github.com/fix-gateway/backend/internal/auth"

// brokerPermissions lists, per topic, the token permissions any one of which
// opens it.
var brokerPermissions = map[string][]string{
	"order.updated":    {auth.PermOrdersRead},
	"trade.created":    {auth.PermTradesRead},
	"marketdata.tick":  auth.MarketDataPermissions,
	MoneyLimitsUpdated: {auth.PermPositionsRead},
	DepoLimitsUpdated:  {auth.PermPositionsRead},
}

func allowedBrokerTopics(permissions, types []string) (map[string]bool, error) {
	topics := map[string]bool{}
	if len(types) == 0 {
		for topic, required := range brokerPermissions {
			if auth.HasAnyPermission(permissions, required...) {
				topics[topic] = true
			}
		}
		return topics, nil
	}
	if len(types) > len(brokerPermissions) {
		return nil, ErrPermission
	}
	for _, topic := range types {
		required, ok := brokerPermissions[topic]
		if !ok || !auth.HasAnyPermission(permissions, required...) {
			return nil, ErrPermission
		}
		topics[topic] = true
	}
	return topics, nil
}
