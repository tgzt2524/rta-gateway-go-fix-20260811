package registry

import (
	"fmt"
	"strings"
	"sync"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/adapter/channel"
	"rta-gateway/internal/adapter/customer"
	"rta-gateway/internal/config"
)

type Registry struct {
	mu       sync.RWMutex
	channels map[string]adapter.ChannelAdapter
}

func New() *Registry {
	r := &Registry{
		channels: make(map[string]adapter.ChannelAdapter),
	}
	r.channels["honor"] = &channel.HonorAdapter{}
	r.channels["qtt"] = &channel.QTTAdapter{}
	r.channels["qianyi"] = &channel.QianyiAdapter{}
	return r
}

func (r *Registry) GetChannel(name string) (adapter.ChannelAdapter, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.channels[name]
	if !ok {
		return nil, fmt.Errorf("channel adapter not found: %s", name)
	}
	return a, nil
}

func routeIsEnabled(route config.RouteConfig) bool {
	return route.Enabled == nil || *route.Enabled
}

// ValidateRoutes rejects enabled routes that cannot be served by this binary.
// Disabled historical routes remain visible in configuration but are not allowed
// to make startup or a valid hot reload fail.
func (r *Registry) ValidateRoutes(routes []config.RouteConfig) error {
	var problems []string
	for _, route := range routes {
		if !routeIsEnabled(route) {
			continue
		}
		if _, err := r.GetChannel(route.ChannelAdapter); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", route.Name, err))
		}
		if _, err := r.GetCustomer(route); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", route.Name, err))
		} else if err := validateCustomerCredentials(route); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", route.Name, err))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid enabled routes: %s", strings.Join(problems, "; "))
	}
	return nil
}

func validateCustomerCredentials(route config.RouteConfig) error {
	required := map[string]string{}
	switch route.CustomerAdapter {
	case "weibo":
		required = map[string]string{"rta_id": "rta_id", "token": "token"}
	case "youyou":
		required = map[string]string{"token": "token"}
	case "zhijie":
		required = map[string]string{"ckey": "ckey", "secret_key": "secret_key"}
	default:
		return nil
	}
	for key, label := range required {
		value := strings.TrimSpace(fmt.Sprint(route.CustomerConfig[key]))
		if value == "" || value == "<nil>" {
			return fmt.Errorf("customer adapter %s requires configured %s", route.CustomerAdapter, label)
		}
	}
	return nil
}

// GetCustomer 根据路由配置动态创建客户适配器
func (r *Registry) GetCustomer(route config.RouteConfig) (adapter.CustomerAdapter, error) {
	switch route.CustomerAdapter {
	case "weibo":
		cfg := customer.WeiboConfig{}
		if v, ok := route.CustomerConfig["rta_id"]; ok {
			cfg.RtaID = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["token"]; ok {
			cfg.Token = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["fid"]; ok {
			cfg.FID = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["test_oaid_map"]; ok {
			if m, ok := v.(map[string]interface{}); ok {
				cfg.TestOAIDMap = make(map[string]string)
				for k, val := range m {
					cfg.TestOAIDMap[k] = fmt.Sprint(val)
				}
			}
		}
		return customer.NewWeiboAdapter(cfg), nil

	case "youyou":
		cfg := customer.YouYouConfig{}
		if v, ok := route.CustomerConfig["channel"]; ok {
			switch vv := v.(type) {
			case int:
				cfg.Channel = vv
			case float64:
				cfg.Channel = int(vv)
			}
		}
		if v, ok := route.CustomerConfig["token"]; ok {
			cfg.Token = fmt.Sprint(v)
		}
		// rtaIdList 支持 JSON 数组或单个整数
		if v, ok := route.CustomerConfig["rta_id_list"]; ok {
			switch vv := v.(type) {
			case []interface{}:
				for _, item := range vv {
					switch id := item.(type) {
					case int:
						cfg.RtaIDList = append(cfg.RtaIDList, id)
					case float64:
						cfg.RtaIDList = append(cfg.RtaIDList, int(id))
					}
				}
			}
		}
		if v, ok := route.CustomerConfig["rta_id"]; ok {
			// 单个 rta_id 也支持
			switch vv := v.(type) {
			case int:
				cfg.RtaIDList = append(cfg.RtaIDList, vv)
			case float64:
				cfg.RtaIDList = append(cfg.RtaIDList, int(vv))
			case string:
				var id int
				fmt.Sscanf(vv, "%d", &id)
				cfg.RtaIDList = append(cfg.RtaIDList, id)
			}
		}
		if v, ok := route.CustomerConfig["test_oaid_map"]; ok {
			if m, ok := v.(map[string]interface{}); ok {
				cfg.TestOAIDMap = make(map[string]string)
				for k, val := range m {
					cfg.TestOAIDMap[k] = fmt.Sprint(val)
				}
			}
		}
		return customer.NewYouYouAdapter(cfg), nil

	case "zhijie":
		cfg := customer.ZhijieConfig{}
		if v, ok := route.CustomerConfig["ckey"]; ok {
			cfg.Ckey = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["secret_key"]; ok {
			cfg.SecretKey = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["test_oaid_map"]; ok {
			if m, ok := v.(map[string]interface{}); ok {
				cfg.TestOAIDMap = make(map[string]string)
				for k, val := range m {
					cfg.TestOAIDMap[k] = fmt.Sprint(val)
				}
			}
		}
		return customer.NewZhijieAdapter(cfg), nil
	}
	return nil, fmt.Errorf("customer adapter not found: %s", route.CustomerAdapter)
}
