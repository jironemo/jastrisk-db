module jastrisk-dbms

go 1.25.0

require (
	github.com/google/btree v1.1.3
	github.com/syndtr/goleveldb v0.0.0
)

replace github.com/syndtr/goleveldb => ./storage-engine
