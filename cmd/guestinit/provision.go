package main

func mountCloudInitSeed() bool {
	device, err := mountSeed()
	if err != nil {
		logf("provision: %v", err)
		return false
	}

	logf("provision: mounted cloud-init seed from %s", device)
	return true
}

func provision() *cloudConfig {
	userData, err := readSeedFile("user-data")
	if err != nil {
		logf("provision: %v", err)
		return nil
	}

	if userData == "" {
		logf("provision: seed carries no user-data")
		return nil
	}

	config, err := parseCloudConfig(userData)
	if err != nil {
		logf("provision: %v", err)
		return nil
	}

	applyCloudConfig(config)

	logf("provision: done")

	return config
}

func configureNetwork(interfaces []string) []string {
	raw, err := readSeedFile("network-config")
	if err != nil {
		logf("network: %v", err)
		return interfaces
	}

	if raw == "" {
		return interfaces
	}

	config, err := parseNetworkConfig(raw)
	if err != nil {
		logf("network: %v", err)
		return interfaces
	}

	return applyNetworkConfig(config, interfaces)
}
