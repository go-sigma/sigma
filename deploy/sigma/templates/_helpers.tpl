{{- define "sigma.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "sigma.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "sigma.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "sigma.labels" -}}
helm.sh/chart: {{ include "sigma.chart" . }}
{{ include "sigma.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "sigma.server.labels" -}}
app.kubernetes.io/name: {{ template "sigma.server" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "sigma.worker.labels" -}}
app.kubernetes.io/name: {{ template "sigma.worker" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "sigma.distribution.labels" -}}
app.kubernetes.io/name: {{ template "sigma.distribution" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "sigma.web.labels" -}}
app.kubernetes.io/name: {{ template "sigma.web" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "sigma.selectorLabels" -}}
app.kubernetes.io/name: {{ include "sigma.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "sigma.server" -}}
  {{- printf "%s-server" (include "sigma.fullname" .) -}}
{{- end -}}

{{- define "sigma.worker" -}}
  {{- printf "%s-worker" (include "sigma.fullname" .) -}}
{{- end -}}

{{- define "sigma.distribution" -}}
  {{- printf "%s-distribution" (include "sigma.fullname" .) -}}
{{- end -}}

{{- define "sigma.web" -}}
{{- printf "%s-web" (include "sigma.fullname" .) -}}
{{- end -}}

{{- define "sigma.postgresql" -}}
{{- printf "%s-postgresql" (include "sigma.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "sigma.rs3" -}}
{{- printf "%s-rs3" (include "sigma.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "sigma.rs3.headless" -}}
{{- printf "%s-headless" (include "sigma.rs3" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "sigma.redis" -}}
{{- printf "%s-redis" (include "sigma.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "sigma.validateExposure" -}}
{{- if and .Values.gateway.enabled .Values.ingress.enabled -}}
{{- fail "gateway.enabled and ingress.enabled are mutually exclusive; enable only one of them" -}}
{{- end -}}
{{- end -}}

{{- define "sigma.serviceAccountName" -}}
{{- default (include "sigma.fullname" .) .Values.serviceAccount.name -}}
{{- end -}}

{{- define "sigma.secret" -}}
{{- printf "%s-secret" .Chart.Name -}}
{{- end -}}

{{- define "sigma.secretEnvFrom" -}}
envFrom:
  - secretRef:
      name: {{ include "sigma.secret" . | quote }}
{{- end -}}

{{- /*
Return the administrator password. It uses config.auth.admin.password when
configured, otherwise it reuses the value stored in the release Secret or
generates a new one. The generated value is cached in .Values for the current
render so the Secret and NOTES.txt show the same password.
*/ -}}
{{- define "sigma.adminPassword" -}}
{{- if .Values.config.auth.admin.password -}}
{{- /* An explicit value always wins, including over a password stored by a previous release. */ -}}
{{- .Values.config.auth.admin.password -}}
{{- else -}}
{{- $password := get .Values "sigmaAdminPassword" | default "" -}}
{{- if not $password -}}
  {{- $existing := lookup "v1" "Secret" .Release.Namespace (include "sigma.secret" .) -}}
  {{- if and $existing $existing.data (index $existing.data "SIGMA_AUTH_ADMIN_PASSWORD") -}}
    {{- $password = index $existing.data "SIGMA_AUTH_ADMIN_PASSWORD" | b64dec -}}
  {{- else -}}
    {{- $password = randAlphaNum 16 -}}
  {{- end -}}
  {{- $_ := set .Values "sigmaAdminPassword" $password -}}
{{- end -}}
{{- $password -}}
{{- end -}}
{{- end -}}
