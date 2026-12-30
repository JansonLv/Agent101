package main

// newProvider 在启动时选择一次实现，配置错误时不回退到 Mock。
func newProvider(settings Settings) (ModelProvider, error) {
	if err := settings.validate(); err != nil {
		return nil, err
	}
	if settings.Provider == "mock" {
		return MockProvider{}, nil
	}
	return NewOpenAICompatibleProvider(settings), nil
}
