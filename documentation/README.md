# Beanstack

Beanstack is a modern cloud native virtualization platform which we call a "cloud substrate".
It provides a set of services for managing virtual machines, containers, networks and volumes and more.
The idea is to provide a cloud native virtualization platform that is easy to operate and easy to extend.
You can use it to run any workload on any infrastructure.

Beanstack performs machine-level authentication between control plane and nodes, but does not implement user-level authentication, authorization or tenancy.
Beanstack assumes a trusted environment and a separate secure network between the control plane and the nodes.
It is up to the user to provide authentication and authorization mechanisms as well as policies for managing and gating resources for each user and/or tenant.

## Beanstack cli

The beanstack cli is a command line interface for beanstack.
It provides a set of commands for managing nodes, instances, networks and volumes, as well as clusters through a concept of profiles.
Each profile can be configured to use a different control plane.
Output is formatted in a human-readable way by default but can also be formatted as json or yaml.

## Control-plane

The beanstack control-plane is the entry point for all beanstack operations.
It provides an api for managing nodes, instances, networks and volumes – the core resources of beanstack.
The control plane uses an rqlite database cluster for storing node state distributed and replicated to ensure high availability.
The control plane instances are stateless and can be scaled horizontally.
Running the database cluster is not part of the beanstack control-plane and needs to be set up separately.
You can run the database cluster nodes on the same machine as the control plane instances or on separate machines.
It is generally recommended to run at least three nodes (for each) for high availability.

## Supervisor

The beanstack supervisor is the trust anchor of the node.
It is responsible for establishing the initial connection with a control plane and setting up trusted communication channels between the control plane and the node.
It is initially the only service that is running and starts of in bootstrap mode where a bootstrap api is available.
Joining a node to a cluster uses this bootstrap api to exchange credential information with the control plane.
The supervisor creates a node configuration file containing all exchanged information.
Afterwards the supervisor shuts down and expects to be restarted by systemd, which will then also start all other services.
After restarting the supervisor service provides monitoring and health endpoints.
This initial bootstrap is insecure, but after bootstrapping all communications are mutually authenticated and encrypted using tls certificates.

## Agent

The beanstack agent provides a control plane facing set of apis for managing and reconciling node resources (vms, containers, networks, ...).
It orchestrates the other internal beanstack services and provides internal facing apis for each service to report status and events back.
An agent has its own local sqlite database for storing node state.

## Network manager

The beanstack network manager provides an internal api for the agent for managing networks on the node.

## Image service

The beanstack image service provides node local image management from oci images, to vm images.
It also enables conversion of image formats and can convert oci images to micro-vm images.
The image service is responsible for caching images locally on the node.

## Metadata service

The beanstack metadata service provides a cloud native metadata service for instances.
It is available to each instance under a link local address and returns cloud-init-based data, as well as custom data and identitiy information.

## Qemu manager

The beanstack qemu manager provides virtual machine capabilities to a beanstack node.

## Micro-vm manager

The beanstack micro-vm manager provides firecracker capabilities to a beanstack node.


## Container manager

The beanstack container manager provides container capabilities to a beanstack node.

## Terminal server

The beanstack terminal server is an executable program that can proxy a terminal session to a beanstack instance.
It does so by reserving a random port on the node and forwarding the connection from an instance.
Each terminal session is isolated from other terminal sessions by running as a separate terminal server process.
Connecting to a terminal server does not require any credentials as it is proxying the serial port/console of the instance.

# Cert-util

Beanstack cert-util is a small utility for creating self-signed certificates.
It is used in the bootstrap process to create the initial certificates for a node.
