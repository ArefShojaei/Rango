package repository

type Repository interface {
	Fetchable
}

type Fetchable interface {
	Fetch() (string, string)
}
