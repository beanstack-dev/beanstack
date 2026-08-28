package main

import "beanstack/internal/guestinit/logging"

func mountCloudInitSeed(log *logging.Logger) bool {
	device, err := mountSeed()
	if err != nil {
		log.Infof("%v", err)
		return false
	}

	log.Infof("mounted cloud-init seed from %s", device)
	return true
}

func provision(log *logging.Logger) *cloudConfig {
	userData, err := readSeedFile("user-data")
	if err != nil {
		log.Errorf("%v", err)
		return nil
	}

	if userData == "" {
		log.Infof("seed carries no user-data")
		return nil
	}

	config, err := parseCloudConfig(log, userData)
	if err != nil {
		log.Errorf("%v", err)
		return nil
	}

	applyCloudConfig(log, config)

	log.Infof("done")

	return config
}

func configureNetwork(log *logging.Logger, interfaces []string) []string {
	raw, err := readSeedFile("network-config")
	if err != nil {
		log.Errorf("%v", err)
		return interfaces
	}

	if raw == "" {
		return interfaces
	}

	config, err := parseNetworkConfig(log, raw)
	if err != nil {
		log.Errorf("%v", err)
		return interfaces
	}

	return applyNetworkConfig(log, config, interfaces)
}
