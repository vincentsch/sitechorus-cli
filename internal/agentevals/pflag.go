package agentevals

import "github.com/spf13/pflag"

type pflagFlag = pflag.Flag

// helpFlag stands for cobra's --help, which a command only gets when it
// runs.
var helpFlag = &pflag.Flag{Name: "help", Shorthand: "h", Value: boolValue{}}

type boolValue struct{}

func (boolValue) String() string   { return "false" }
func (boolValue) Set(string) error { return nil }
func (boolValue) Type() string     { return "bool" }
