package db

type Transaction interface {
	//Nodes() repositories.NodeRepository
	//Instances() repositories.InstanceRepository
	Commit() error
	Rollback() error
}
