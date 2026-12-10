// Package pipelinerun holds helpers shared by the `krci pipelinerun` verbs and
// `krci project build`: validation, column headers, key=value parsing, row,
// read and dry-run rendering, and the status color.
package pipelinerun

// Headers is the column set of the `pipelinerun start` row.
var Headers = []string{"NAME", "STATUS", "PROJECT", "PR", "AUTHOR", "TYPE", "STARTED", "DURATION"}
