package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var stopError = errors.New("stopping of processing")
var eofError = errors.New("eof")
var badDataError = errors.New("bad data")

type Iterator[T any] interface {
	Next() (T, error)
	HasNext() bool
	Reset()
}

type iteratorImpl[T any] struct {
	source         []T
	index          int
	errorIndex     int
	generatedError error
}

func (i *iteratorImpl[T]) Next() (T, error) {
	var defaultValue T
	if !i.HasNext() {
		return defaultValue, eofError
	}
	defer func() { i.index++ }()
	if i.index == i.errorIndex {
		return defaultValue, i.generatedError
	}
	return i.source[i.index], nil
}

func (i *iteratorImpl[T]) HasNext() bool {
	return i.index < len(i.source)
}

func (i *iteratorImpl[T]) Reset() {
	i.index = 0
}

func newSimpleIterator[T any](source []T) Iterator[T] {
	return &iteratorImpl[T]{source: source, index: 0, errorIndex: -1, generatedError: nil}
}

func newIteratorWithError[T any](source []T, errorIndex int, generatedError error) Iterator[T] {
	return &iteratorImpl[T]{source: source, index: 0, errorIndex: errorIndex, generatedError: generatedError}
}

func processIteration[T any](ctx context.Context, iter Iterator[T], f func(T), endChannel chan<- struct{}, errorChannel chan<- error) {
	select {
	case <-ctx.Done():
		errorChannel <- stopError
		return
	default:
	}
	if !iter.HasNext() {
		endChannel <- struct{}{}
		return
	}
	value, valueError := iter.Next()
	if valueError != nil {
		errorChannel <- valueError
		return
	}
	f(value)
	processIteration(ctx, iter, f, endChannel, errorChannel)
}

func processIterator[T any](ctx context.Context, iter Iterator[T], f func(T)) error {
	endChannel := make(chan struct{})
	defer close(endChannel)
	errorChannel := make(chan error)
	defer close(errorChannel)
	go processIteration(ctx, iter, f, endChannel, errorChannel)
	select {
	case <-endChannel:
		return nil
	case processError := <-errorChannel:
		return processError
	}
}

func main() {
	// Task: we must process all data in the Iterator without using of any kind of loops
	simpleContext := context.Background()
	fmt.Println("Processing data without error:")
	simpleNumberIterator := newSimpleIterator([]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	withoutErr := processIterator(simpleContext,
		simpleNumberIterator,
		func(number int) { fmt.Printf("Processed: %d\n", number) })
	if withoutErr != nil {
		panic(withoutErr)
	}
	fmt.Println("Processing data with error:")
	numberIteratorWithError := newIteratorWithError([]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 5, badDataError)
	dataErr := processIterator(simpleContext,
		numberIteratorWithError,
		func(number int) { fmt.Printf("Processed: %d\n", number) })
	if dataErr == nil {
		panic("expected bad data error")
	}
	fmt.Printf("Error found: %v\n", dataErr)
	timeoutContext, cancel := context.WithTimeout(simpleContext, 3*time.Second)
	defer cancel()
	simpleNumberIterator.Reset()
	stopErr := processIterator(timeoutContext,
		simpleNumberIterator,
		func(number int) {
			fmt.Printf("Processed: %d\n", number)
			time.Sleep(2 * time.Second)
		})
	if stopErr == nil {
		panic("expected stop error")
	}
	fmt.Printf("Error found: %v\n", stopErr)
}
