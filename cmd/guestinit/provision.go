package main

func provision() {
	device, err := mountSeed()
	if err != nil {
		logf("provision: %v", err)
		return
	}

	logf("provision: mounted cloud-init seed from %s", device)

	userData, err := readSeedFile("user-data")
	if err != nil {
		logf("provision: %v", err)
		return
	}

	if userData == "" {
		logf("provision: seed carries no user-data")
		return
	}

	config, err := parseCloudConfig(userData)
	if err != nil {
		logf("provision: %v", err)
		return
	}

	applyCloudConfig(config)

	logf("provision: done")
}
