{{- /*
  Optional migration init container (ADR-045 §5): a workload template that
  sets the migrateArgs input gets an init container "migrate" in its
  Deployment. It copies the first app container (image, environment, secret
  references, mounts, security context and resources) without ports, probes
  or lifecycle hooks and runs it with migrateArgs. Kubernetes runs it before
  the application in every new Pod; the migration must lock and be idempotent.
*/ -}}
{{- $e := get .Input.workload.spec "workloadExecution" | default (dict) -}}
{{- $inputs := get $e "inputs" | default (dict) -}}
{{- $args := get $inputs "migrateArgs" | default (list) -}}
{{- if gt (len $args) 0 -}}
{{- $first := "" -}}
{{- range $name := keys .Input.workload.spec.containers -}}
{{- $declared := get $.Input.workload.spec.containers $name -}}
{{- if and (eq $first "") (or (not (get $declared "role")) (eq $declared.role "app")) }}{{ $first = $name }}{{ end -}}
{{- end -}}
{{- range $i, $m := .Manifests -}}{{- if eq $m.kind "Deployment" -}}
{{- $pod := $m.spec.template.spec -}}
{{- $c := dict -}}
{{- range $x := $pod.containers }}{{ if eq $x.name $first }}{{ $c = deepCopy $x }}{{ end }}{{ end -}}
{{- if gt (len $c) 0 -}}
{{- $_ := set $c "name" "migrate" -}}
{{- $_ := set $c "args" $args -}}
{{- range $field := list "ports" "readinessProbe" "livenessProbe" "startupProbe" "lifecycle" "restartPolicy" -}}{{- $_ := unset $c $field -}}{{- end -}}
{{- $init := append (get $pod "initContainers" | default (list)) $c }}
- op: set
  path: "{{ $i }}.spec.template.spec.initContainers"
  value: {{ toJson $init }}
{{ end -}}
{{- end -}}{{- end -}}
{{- end -}}
