/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package cmd

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/grafana/loki/pkg/push"
	"github.com/prometheus/common/model"
	"github.com/spf13/cobra"

	"github.com/tschaefer/loki-push-client/internal/version"
	"github.com/tschaefer/loki-push-client/pkg/client"
)

var cmd = &cobra.Command{
	Use:     "loki-pcli LOGLINE",
	Short:   "Loki Push Client",
	Long:    "loki push client pushes a single-entry to Loki with optional labels and metadata information.",
	PreRun:  preRunCmd,
	Run:     runCmd,
	Example: "  loki-pcli --labels host=sparrow.example.com,service=bash --metadata level=info 'Starting script'",
}

var keyPattern *regexp.Regexp

func init() {
	cmd.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)

	cmd.Flags().String("entrypoint", "http://localhost:3100/loki/api/v1/push", "Loki API push entrypoint")
	cmd.Flags().String("tenant-id", "", "Loki Tenant ID")
	cmd.Flags().StringSlice("labels", nil, "Loki entry labels")
	cmd.Flags().StringSlice("metadata", nil, "Loki entry structured metadata")
	cmd.Flags().BoolP("version", "v", false, "version for loki-push-client")

	keyPattern = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]*$")
}

func preRunCmd(cmd *cobra.Command, args []string) {
	if cmd.Flags().Changed("version") {
		version.Print()
		os.Exit(0)
	}

	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "Error: accepts 1 arg(s), received %d\n", len(args))
		_ = cmd.Usage()
		os.Exit(1)
	}
}

func runCmd(cmd *cobra.Command, args []string) {
	entrypoint, _ := cmd.Flags().GetString("entrypoint")
	tenantID, _ := cmd.Flags().GetString("tenant-id")
	labels, _ := cmd.Flags().GetStringSlice("labels")
	metadata, _ := cmd.Flags().GetStringSlice("metadata")
	logLine := args[0]

	effectiveLabels := model.LabelSet{
		"loki_push_client": model.LabelValue(version.Release()),
	}
	for _, label := range labels {
		key, value, err := parseKV(label)
		cobra.CheckErr(err)

		effectiveLabels[model.LabelName(key)] = model.LabelValue(value)
	}

	effectiveMetadata := make(push.LabelsAdapter, 0)
	for _, data := range metadata {
		key, value, err := parseKV(data)
		cobra.CheckErr(err)

		effectiveMetadata = append(effectiveMetadata, push.LabelAdapter{
			Name:  key,
			Value: value,
		})
	}

	client := client.NewLokiPushClient(entrypoint, effectiveLabels)
	if tenantID != "" {
		client.TenantID = tenantID
	}

	err := client.SendEntry(time.Now(), logLine, effectiveMetadata, nil)
	cobra.CheckErr(err)
}

func parseKV(kv string) (string, string, error) {
	if !strings.Contains(kv, "=") {
		return "", "", errors.New("invalid label: " + kv)
	}

	pairs := strings.SplitN(kv, "=", 2)
	key := pairs[0]
	value := pairs[1]

	if matched := keyPattern.MatchString(key); !matched {
		return "", "", errors.New("invalid key: " + key)
	}

	if value == "" {
		return "", "", errors.New("invalid value: " + value)
	}

	return key, value, nil
}

func Execute() {
	err := cmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}
