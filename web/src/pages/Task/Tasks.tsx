/**
 * Copyright 2023 sigma
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

import axios from "axios";
import { CronExpressionParser } from "cron-parser";
import dayjs from "dayjs";
import { EllipsisVertical, Info, Play, SquarePen } from "lucide-react";
import { Fragment, useEffect, useRef, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import Toast from "react-hot-toast";
import { useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";

import Header from "@/components/Header";
import IMenu from "@/components/Menu";
import Notification from "@/components/Notification";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tooltip as UITooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useTranslation } from "@/i18n/useTranslation";
import {
  IDaemonGcLatestRunner,
  IDaemonGcRuleItem,
  IDaemonGcRuleList,
  IGcArtifactRule,
  IGcBlobRule,
  IGcRepositoryRule,
  IGcTagRule,
  IHTTPError,
} from "@/interfaces";

const retentionAmountType = [
  { id: 1, name: "Day" },
  { id: 2, name: "Quantity" },
];

function FieldInfoLabel({
  children,
  hint,
  required = false,
}: {
  children: React.ReactNode;
  hint?: string;
  required?: boolean;
}) {
  return (
    <label className="block text-sm/6 font-medium text-foreground my-auto">
      <span className="flex items-center gap-1.5">
        <span className="inline-flex w-3 shrink-0 justify-center text-red-600">
          {required ? "*" : null}
        </span>
        <span className="whitespace-nowrap leading-6">{children}</span>
        {hint && (
          <UITooltip>
            <TooltipTrigger className="inline-flex shrink-0 text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground">
              <Info className="size-3.5" aria-hidden="true" />
              <span className="sr-only">{hint}</span>
            </TooltipTrigger>
            <TooltipContent className="max-w-sm">{hint}</TooltipContent>
          </UITooltip>
        )}
      </span>
    </label>
  );
}

function TaskRow({
  title,
  running,
  lastRun,
  nextRun,
  onOpen,
  onUpdate,
  onRun,
  runDisabled,
}: {
  title: string;
  running: boolean;
  lastRun?: string;
  nextRun?: string;
  onOpen?: () => void;
  onUpdate: () => void;
  onRun: () => void;
  runDisabled: boolean;
}) {
  const { t } = useTranslation();
  return (
    <TableRow>
      <TableCell className={onOpen ? "cursor-pointer" : undefined} onClick={onOpen}>
        <span>{title}</span>
      </TableCell>
      <TableCell className="text-right text-muted-foreground">
        {running ? "true" : "false"}
      </TableCell>
      <TableCell className="text-right text-muted-foreground">{lastRun ?? "-"}</TableCell>
      <TableCell className="text-right text-muted-foreground">{nextRun ?? "-"}</TableCell>
      <TableCell className="text-center">
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                variant="ghost"
                size="icon-sm"
                className="size-8 text-muted-foreground data-popup-open:bg-muted"
              >
                <EllipsisVertical />
                <span className="sr-only">{t("common.openOptions")}</span>
              </Button>
            }
          />
          <DropdownMenuContent align="end" className="w-32">
            <DropdownMenuItem onClick={onUpdate}>
              <SquarePen />
              <span>{t("common.update")}</span>
            </DropdownMenuItem>
            <DropdownMenuItem disabled={runDisabled} onClick={onRun}>
              <Play />
              <span>{t("common.run")}</span>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
    </TableRow>
  );
}

export default function ({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const location = useLocation();
  const navigate = useNavigate();

  const { namespace } = useParams<{ namespace: string }>();
  const [searchParams] = useSearchParams();
  const namespaceId = searchParams.get("namespace_id") || "";
  const isSettings = location.pathname.startsWith("/settings");

  const [gcRepositoryRuleExist, setGcRepositoryRuleExist] = useState(false);
  const [gcRepositoryRuleConfigModal, setGcRepositoryRuleConfigModal] = useState(false);
  const [gcRepositoryRuleRetentionDays, setGcRepositoryRuleRetentionDays] = useState<
    string | number
  >(0);
  const [gcRepositoryRuleRetentionDaysValid, setGcRepositoryRuleRetentionDaysValid] =
    useState(true);
  useEffect(() => {
    setGcRepositoryRuleRetentionDaysValid(
      Number.isInteger(gcRepositoryRuleRetentionDays) &&
        parseInt(gcRepositoryRuleRetentionDays.toString()) >= 0 &&
        parseInt(gcRepositoryRuleRetentionDays.toString()) <= 180,
    );
  }, [gcRepositoryRuleRetentionDays]);
  const [gcRepositoryRuleCronEnabled, setGcRepositoryRuleCronEnabled] = useState(false);
  const [gcRepositoryRuleCronRule, setGcRepositoryRuleCronRule] = useState("");
  const [gcRepositoryRuleCronRuleValid, setGcRepositoryRuleCronRuleValid] = useState(true);
  const [gcRepositoryRuleCronRuleNextRunAt, setGcRepositoryRuleCronRuleNextRunAt] = useState("");
  const [gcRepositoryLatestRunner, setGcRepositoryLatestRunner] = useState<IDaemonGcLatestRunner>(
    {},
  );
  const [gcRepositoryRule, setGcRepositoryRule] = useState<IGcRepositoryRule>(
    {} as IGcRepositoryRule,
  );

  const [gcTagRuleExist, setGcTagRuleExist] = useState(false);
  const [gcTagRuleConfigModal, setGcTagRuleConfigModal] = useState(false);
  const [gcTagRuleRetentionPattern, setGcTagRuleRetentionPattern] = useState("");
  const [gcTagRuleRetentionPatternValid, setGcTagRuleRetentionPatternValid] = useState(true);
  const [gcTagRuleRetentionType, setGcTagRuleRetentionType] = useState("Day");
  const [gcTagRuleRetentionAmount, setGcTagRuleRetentionAmount] = useState<string | number>(1);
  const [gcTagRuleRetentionAmountValid, setGcTagRuleRetentionAmountValid] = useState(true);
  useEffect(() => {
    setGcTagRuleRetentionAmountValid(
      Number.isInteger(gcTagRuleRetentionAmount) &&
        parseInt(gcTagRuleRetentionAmount.toString()) >= 1 &&
        parseInt(gcTagRuleRetentionAmount.toString()) <= 180,
    );
  }, [gcTagRuleRetentionAmount]);
  const [gcTagRuleCronEnabled, setGcTagRuleCronEnabled] = useState(false);
  const [gcTagRuleCronRule, setGcTagRuleCronRule] = useState("");
  const [gcTagRuleCronRuleValid, setGcTagRuleCronRuleValid] = useState(true);
  const [gcTagRuleCronRuleNextRunAt, setGcTagRuleCronRuleNextRunAt] = useState("");
  const [gcTagLatestRunner, setGcTagLatestRunner] = useState<IDaemonGcLatestRunner>({});
  const [gcTagRule, setGcTagRule] = useState<IGcTagRule>({} as IGcTagRule);

  const [gcArtifactRuleExist, setGcArtifactRuleExist] = useState(false);
  const [gcArtifactRuleConfigModal, setGcArtifactRuleConfigModal] = useState(false);
  const [gcArtifactRuleRetentionDays, setGcArtifactRuleRetentionDays] = useState<string | number>(
    0,
  );
  const [gcArtifactRuleRetentionDaysValid, setGcArtifactRuleRetentionDaysValid] = useState(true);
  useEffect(() => {
    setGcArtifactRuleRetentionDaysValid(
      Number.isInteger(gcArtifactRuleRetentionDays) &&
        parseInt(gcArtifactRuleRetentionDays.toString()) >= 0 &&
        parseInt(gcArtifactRuleRetentionDays.toString()) <= 180,
    );
  }, [gcArtifactRuleRetentionDays]);
  const [gcArtifactCronEnabled, setGcArtifactCronEnabled] = useState(false);
  const [gcArtifactRuleCronRule, setGcArtifactRuleCronRule] = useState("");
  const [gcArtifactRuleCronRuleValid, setGcArtifactRuleCronRuleValid] = useState(true);
  const [gcArtifactRuleCronRuleNextRunAt, setGcArtifactRuleCronRuleNextRunAt] = useState("");
  const [gcArtifactLatestRunner, setGcArtifactLatestRunner] = useState<IDaemonGcLatestRunner>({});
  const [gcArtifactRule, setGcArtifactRule] = useState<IGcArtifactRule>({} as IGcArtifactRule);

  const [gcBlobRuleExist, setGcBlobRuleExist] = useState(false);
  const [gcBlobRuleConfigModal, setGcBlobRuleConfigModal] = useState(false);
  const [gcBlobRuleRetentionDays, setGcBlobRuleRetentionDays] = useState<string | number>(3);
  const [gcBlobRuleRetentionDaysValid, setGcBlobRuleRetentionDaysValid] = useState(true);
  useEffect(() => {
    setGcBlobRuleRetentionDaysValid(
      Number.isInteger(gcBlobRuleRetentionDays) &&
        parseInt(gcBlobRuleRetentionDays.toString()) >= 0 &&
        parseInt(gcBlobRuleRetentionDays.toString()) <= 180,
    );
  }, [gcBlobRuleRetentionDays]);
  const [gcBlobRuleCronEnabled, setGcBlobRuleCronEnabled] = useState(false);
  const [gcBlobRuleCronRule, setGcBlobRuleCronRule] = useState("");
  const [gcBlobRuleCronRuleValid, setGcBlobRuleCronRuleValid] = useState(true);
  const [gcBlobRuleCronRuleNextRunAt, setGcBlobRuleCronRuleNextRunAt] = useState("");
  const [gcBlobLatestRunner, setGcBlobLatestRunner] = useState<IDaemonGcLatestRunner>({});
  const [gcBlobRule, setGcBlobRule] = useState<IGcBlobRule>({} as IGcBlobRule);

  const [refreshState, setRefreshState] = useState({});

  // While a config dialog is open the form owns the values: polling must not overwrite what the
  // user is editing.
  const configModalOpenRef = useRef(false);
  useEffect(() => {
    configModalOpenRef.current =
      gcRepositoryRuleConfigModal ||
      gcTagRuleConfigModal ||
      gcArtifactRuleConfigModal ||
      gcBlobRuleConfigModal;
  }, [
    gcRepositoryRuleConfigModal,
    gcTagRuleConfigModal,
    gcArtifactRuleConfigModal,
    gcBlobRuleConfigModal,
  ]);

  useEffect(() => {
    const timer = setInterval(() => {
      setRefreshState({});
    }, 5000);
    return () => {
      clearInterval(timer);
    };
  }, []);

  useEffect(() => {
    if (!isSettings && namespaceId === "") {
      return;
    }
    const url = isSettings
      ? `${localServer}/api/v1/daemons/`
      : `${localServer}/api/v1/daemons/?namespace_id=${namespaceId}`;
    axios
      .get(url)
      .then((response) => {
        if (response?.status !== 200) {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
          return;
        }
        const rules = new Map<string, IDaemonGcRuleItem>();
        ((response.data as IDaemonGcRuleList).items ?? []).forEach((rule) =>
          rules.set(rule.type, rule),
        );

        const repositoryRule = rules.get("GcRepository");
        setGcRepositoryRuleExist(repositoryRule !== undefined);
        if (repositoryRule) {
          setGcRepositoryRule(repositoryRule);
          setGcRepositoryLatestRunner(repositoryRule.latest_runner ?? {});
          if (!configModalOpenRef.current) {
            setGcRepositoryRuleRetentionDays(repositoryRule.retention_day);
            setGcRepositoryRuleCronEnabled(repositoryRule.cron_enabled);
            setGcRepositoryRuleCronRule(repositoryRule.cron_rule ?? "");
          }
        }

        const tagRule = rules.get("GcTag");
        setGcTagRuleExist(tagRule !== undefined);
        if (tagRule) {
          setGcTagRule(tagRule as IGcTagRule);
          setGcTagLatestRunner(tagRule.latest_runner ?? {});
          if (!configModalOpenRef.current) {
            setGcTagRuleCronEnabled(tagRule.cron_enabled);
            setGcTagRuleRetentionType(tagRule.retention_rule_type ?? "Day");
            setGcTagRuleRetentionAmount(tagRule.retention_rule_amount ?? 1);
            setGcTagRuleRetentionPattern(tagRule.retention_pattern ?? "");
            setGcTagRuleCronRule(tagRule.cron_rule ?? "");
          }
        }

        const artifactRule = rules.get("GcArtifact");
        setGcArtifactRuleExist(artifactRule !== undefined);
        if (artifactRule) {
          setGcArtifactRule(artifactRule);
          setGcArtifactLatestRunner(artifactRule.latest_runner ?? {});
          if (!configModalOpenRef.current) {
            setGcArtifactRuleRetentionDays(artifactRule.retention_day);
            setGcArtifactCronEnabled(artifactRule.cron_enabled);
            setGcArtifactRuleCronRule(artifactRule.cron_rule ?? "");
          }
        }

        if (isSettings) {
          const blobRule = rules.get("GcBlob");
          setGcBlobRuleExist(blobRule !== undefined);
          if (blobRule) {
            setGcBlobRule(blobRule);
            setGcBlobLatestRunner(blobRule.latest_runner ?? {});
            if (!configModalOpenRef.current) {
              setGcBlobRuleRetentionDays(blobRule.retention_day);
              setGcBlobRuleCronEnabled(blobRule.cron_enabled);
              setGcBlobRuleCronRule(blobRule.cron_rule ?? "");
            }
          }
        }
      })
      .catch((error) => {
        const errorcode = error.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  }, [refreshState, localServer, namespaceId, isSettings]);

  useEffect(() => {
    if (gcArtifactCronEnabled && gcArtifactRuleCronRule.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/cron`, {
          cron: gcArtifactRuleCronRule,
        })
        .then((response) => {
          if (response?.status === 204) {
            setGcArtifactRuleCronRuleValid(true);
            let next = CronExpressionParser.parse(gcArtifactRuleCronRule).next();
            setGcArtifactRuleCronRuleNextRunAt(
              `${dayjs(next.toDate()).format("YYYY-MM-DD HH:mm")}`,
            );
          } else {
            setGcArtifactRuleCronRuleValid(false);
          }
        })
        .catch((error) => {
          console.log(error);
          setGcArtifactRuleCronRuleValid(false);
        });
    }
  }, [gcArtifactRuleCronRule, gcArtifactCronEnabled, localServer]);

  useEffect(() => {
    if (gcTagRuleRetentionPattern.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/regexp`, {
          regexp: gcTagRuleRetentionPattern,
        })
        .then((response) => {
          if (response?.status === 204) {
            setGcTagRuleRetentionPatternValid(true);
          } else {
            setGcTagRuleRetentionPatternValid(false);
          }
        })
        .catch((error) => {
          console.log(error);
          setGcTagRuleRetentionPatternValid(false);
        });
    }
  }, [gcTagRuleRetentionPattern, localServer]);

  useEffect(() => {
    if (gcRepositoryRuleCronEnabled && gcRepositoryRuleCronRule.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/cron`, {
          cron: gcRepositoryRuleCronRule,
        })
        .then((response) => {
          if (response?.status === 204) {
            setGcRepositoryRuleCronRuleValid(true);
            let next = CronExpressionParser.parse(gcRepositoryRuleCronRule).next();
            setGcRepositoryRuleCronRuleNextRunAt(
              `${dayjs(next.toDate()).format("YYYY-MM-DD HH:mm")}`,
            );
          } else {
            setGcRepositoryRuleCronRuleValid(false);
          }
        })
        .catch((error) => {
          console.log(error);
          setGcRepositoryRuleCronRuleValid(false);
        });
    }
  }, [gcRepositoryRuleCronRule, gcRepositoryRuleCronEnabled, localServer]);

  useEffect(() => {
    if (gcBlobRuleCronEnabled && gcBlobRuleCronRule.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/cron`, {
          cron: gcBlobRuleCronRule,
        })
        .then((response) => {
          if (response?.status === 204) {
            setGcBlobRuleCronRuleValid(true);
            let next = CronExpressionParser.parse(gcBlobRuleCronRule).next();
            setGcBlobRuleCronRuleNextRunAt(`${dayjs(next.toDate()).format("YYYY-MM-DD HH:mm")}`);
          } else {
            setGcBlobRuleCronRuleValid(false);
          }
        })
        .catch((error) => {
          console.log(error);
          setGcBlobRuleCronRuleValid(false);
        });
    }
  }, [gcBlobRuleCronRule, gcBlobRuleCronEnabled, localServer]);

  useEffect(() => {
    if (gcTagRuleCronEnabled && gcTagRuleCronRule.length > 0) {
      axios
        .post(localServer + `/api/v1/validators/cron`, {
          cron: gcTagRuleCronRule,
        })
        .then((response) => {
          if (response?.status === 204) {
            setGcTagRuleCronRuleValid(true);
            let next = CronExpressionParser.parse(gcTagRuleCronRule).next();
            setGcTagRuleCronRuleNextRunAt(`${dayjs(next.toDate()).format("YYYY-MM-DD HH:mm")}`);
          } else {
            setGcTagRuleCronRuleValid(false);
          }
        })
        .catch((error) => {
          console.log(error);
          setGcTagRuleCronRuleValid(false);
        });
    }
  }, [gcTagRuleCronRule, gcTagRuleCronEnabled, localServer]);

  const createOrUpdateGcRepository = () => {
    if (!(
      gcRepositoryRuleRetentionDaysValid &&
      ((gcRepositoryRuleCronEnabled && gcRepositoryRuleCronRuleValid) ||
        !gcRepositoryRuleCronEnabled)
    )) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (gcRepositoryRuleCronEnabled && gcRepositoryRuleCronRule == "") {
      setGcRepositoryRuleCronRuleValid(false);
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    const data: { [key: string]: any } = {
      retention_day: gcRepositoryRuleRetentionDays,
      cron_enabled: gcRepositoryRuleCronEnabled,
    };
    if (gcRepositoryRuleCronEnabled) {
      data["cron_rule"] = gcRepositoryRuleCronRule;
    }
    axios
      .put(localServer + `/api/v1/daemons/gc-repository/${namespaceId}/`, data)
      .then((response) => {
        if (response?.status === 204) {
          let message = "Create garbage collect empty repository config success";
          if (gcRepositoryRuleExist) {
            message = "Update garbage collect empty repository config success";
          }
          Toast.success(message);
          setGcRepositoryRuleConfigModal(false);
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createOrUpdateGcArtifact = () => {
    if (!(
      gcArtifactRuleRetentionDaysValid &&
      ((gcArtifactCronEnabled && gcArtifactRuleCronRuleValid) || !gcArtifactCronEnabled)
    )) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (gcArtifactCronEnabled && gcArtifactRuleCronRule == "") {
      setGcArtifactRuleCronRuleValid(false);
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    const data: { [key: string]: any } = {
      retention_day: gcArtifactRuleRetentionDays,
      cron_enabled: gcArtifactCronEnabled,
    };
    if (gcArtifactCronEnabled) {
      data["cron_rule"] = gcArtifactRuleCronRule;
    }
    axios
      .put(localServer + `/api/v1/daemons/gc-artifact/${namespaceId}/`, data)
      .then((response) => {
        if (response?.status === 204) {
          let message = "Create garbage collect artifact config success";
          if (gcArtifactRuleExist) {
            message = "Update garbage collect artifact config success";
          }
          Toast.success(message);
          setGcArtifactRuleConfigModal(false);
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createOrUpdateGcBlob = () => {
    if (!(
      gcBlobRuleRetentionDaysValid &&
      ((gcBlobRuleCronEnabled && gcBlobRuleCronRuleValid) || !gcBlobRuleCronEnabled)
    )) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (gcBlobRuleCronEnabled && gcBlobRuleCronRule == "") {
      setGcBlobRuleCronRuleValid(false);
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    const data: { [key: string]: any } = {
      retention_day: gcBlobRuleRetentionDays,
      cron_enabled: gcBlobRuleCronEnabled,
    };
    if (gcBlobRuleCronEnabled) {
      data["cron_rule"] = gcBlobRuleCronRule;
    }
    axios
      .put(localServer + `/api/v1/daemons/gc-blob/${namespaceId}/`, data)
      .then((response) => {
        if (response?.status === 204) {
          let message = "Create garbage collect blob config success";
          if (gcBlobRuleExist) {
            message = "Update garbage collect blob config success";
          }
          Toast.success(message);
          setGcBlobRuleConfigModal(false);
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createOrUpdateGcTag = () => {
    if (!(
      gcTagRuleRetentionAmountValid &&
      ((gcTagRuleCronEnabled && gcTagRuleCronRuleValid) || !gcTagRuleCronEnabled)
    )) {
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (gcTagRuleCronEnabled && gcTagRuleCronRule == "") {
      setGcTagRuleCronRuleValid(false);
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    if (gcTagRuleRetentionPattern != "" && !gcTagRuleRetentionPatternValid) {
      setGcTagRuleRetentionPatternValid(false);
      Notification({
        level: "warning",
        title: "Form validate failed",
        message: "Please check the field in the form.",
      });
      return;
    }
    const data: { [key: string]: any } = {
      retention_rule_type: gcTagRuleRetentionType,
      retention_rule_amount: gcTagRuleRetentionAmount,
      cron_enabled: gcTagRuleCronEnabled,
    };
    if (gcTagRuleCronEnabled) {
      data["cron_rule"] = gcTagRuleCronRule;
    }
    if (gcTagRuleRetentionPattern != "") {
      data["retention_pattern"] = gcTagRuleRetentionPattern;
    }
    axios
      .put(localServer + `/api/v1/daemons/gc-tag/${namespaceId}/`, data)
      .then((response) => {
        if (response?.status === 204) {
          let message = "Create garbage collect tag config success";
          if (gcTagRuleExist) {
            message = "Update garbage collect tag config success";
          }
          Toast.success(message);
          setGcTagRuleConfigModal(false);
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createGcRepositoryRunner = () => {
    axios
      .post(localServer + `/api/v1/daemons/gc-repository/${namespaceId}/runners/`, {})
      .then((response) => {
        if (response?.status === 201) {
          Toast.success("Garbage collect repository task will run in seconds");
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createGcTagRunner = () => {
    axios
      .post(localServer + `/api/v1/daemons/gc-tag/${namespaceId}/runners/`, {})
      .then((response) => {
        if (response?.status === 201) {
          Toast.success("Garbage collect tag task will run in seconds");
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createGcArtifactRunner = () => {
    axios
      .post(localServer + `/api/v1/daemons/gc-artifact/${namespaceId}/runners/`, {})
      .then((response) => {
        if (response?.status === 201) {
          Toast.success("Garbage collect artifact task will run in seconds");
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  const createGcBlobRunner = () => {
    axios
      .post(localServer + `/api/v1/daemons/gc-blob/${namespaceId}/runners/`, {})
      .then((response) => {
        if (response?.status === 201) {
          Toast.success("Garbage collect blob task will run in seconds");
          setRefreshState({});
        } else {
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((error) => {
        const errorcode = error.response.data as IHTTPError;
        Notification({ level: "warning", title: errorcode.title, message: errorcode.description });
      });
  };

  return (
    <Fragment>
      <HelmetProvider>
        <Helmet>
          <title>
            sigma -{" "}
            {location.pathname.startsWith("/settings") ? "Settings Tasks" : "Namespace Tasks"}
          </title>
        </Helmet>
      </HelmetProvider>
      <div className="min-h-screen flex overflow-hidden bg-background">
        <IMenu
          localServer={localServer}
          item={isSettings ? "tasks" : "repositories"}
          namespace={namespace}
          namespace_id={namespaceId || ""}
        />
        <div className="flex flex-col w-0 flex-1 overflow-hidden h-screen">
          <main className="relative z-0 focus:outline-none">
            <Header title={t("common.task")} />
          </main>
          <div className="flex min-h-0 flex-1 overflow-hidden **:data-[slot=table-container]:h-full **:data-[slot=table-container]:overflow-y-auto">
            <div className="w-full">
              <Table>
                <TableHeader className="[&_th]:font-normal">
                  <TableRow>
                    <TableHead>{t("common.task")}</TableHead>
                    <TableHead className="text-right">{t("common.running")}</TableHead>
                    <TableHead className="text-right">{t("task.lastTrigger")}</TableHead>
                    <TableHead className="text-right">{t("task.nextTrigger")}</TableHead>
                    <TableHead className="text-center">{t("common.action")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {!isSettings && (
                    <>
                      <TaskRow
                        title="Garbage collect the empty repositories"
                        running={gcRepositoryRuleExist && !!gcRepositoryRule.is_running}
                        lastRun={
                          gcRepositoryRuleExist && gcRepositoryLatestRunner.started_at != undefined
                            ? gcRepositoryLatestRunner.started_at
                            : "-"
                        }
                        nextRun={
                          gcRepositoryRuleExist &&
                          gcRepositoryRule.cron_enabled &&
                          gcRepositoryRule.cron_next_trigger != undefined
                            ? gcRepositoryRule.cron_next_trigger
                            : "-"
                        }
                        onOpen={
                          gcRepositoryRuleExist
                            ? () =>
                                navigate(
                                  `/namespaces/${namespace}/tasks/gc-repository?namespace_id=${namespaceId}`,
                                )
                            : undefined
                        }
                        onUpdate={() => {
                          setGcRepositoryRuleRetentionDays(
                            gcRepositoryRuleExist ? gcRepositoryRule.retention_day : 0,
                          );
                          setGcRepositoryRuleCronEnabled(
                            gcRepositoryRuleExist ? gcRepositoryRule.cron_enabled : false,
                          );
                          setGcRepositoryRuleCronRule(
                            gcRepositoryRuleExist ? (gcRepositoryRule.cron_rule ?? "") : "",
                          );
                          setGcRepositoryRuleConfigModal(true);
                        }}
                        onRun={createGcRepositoryRunner}
                        runDisabled={!gcRepositoryRuleExist}
                      />
                      <TaskRow
                        title="Garbage collect the tags"
                        running={gcTagRuleExist && !!gcTagRule.is_running}
                        lastRun={
                          gcTagRuleExist && gcTagLatestRunner.started_at != undefined
                            ? gcTagLatestRunner.started_at
                            : "-"
                        }
                        nextRun={
                          gcTagRuleExist &&
                          gcTagRule.cron_enabled &&
                          gcTagRule.cron_next_trigger != undefined
                            ? gcTagRule.cron_next_trigger
                            : "-"
                        }
                        onOpen={
                          gcTagRuleExist
                            ? () =>
                                navigate(
                                  `/namespaces/${namespace}/tasks/gc-tag?namespace_id=${namespaceId}`,
                                )
                            : undefined
                        }
                        onUpdate={() => {
                          setGcTagRuleRetentionType(
                            gcTagRuleExist ? gcTagRule.retention_rule_type : "Day",
                          );
                          setGcTagRuleRetentionAmount(
                            gcTagRuleExist ? gcTagRule.retention_rule_amount : 1,
                          );
                          setGcTagRuleRetentionPattern(
                            gcTagRuleExist ? (gcTagRule.retention_pattern ?? "") : "",
                          );
                          setGcTagRuleCronEnabled(gcTagRuleExist ? gcTagRule.cron_enabled : false);
                          setGcTagRuleCronRule(gcTagRuleExist ? (gcTagRule.cron_rule ?? "") : "");
                          setGcTagRuleConfigModal(true);
                        }}
                        onRun={createGcTagRunner}
                        runDisabled={!gcTagRuleExist}
                      />
                      <TaskRow
                        title="Garbage collect the artifacts"
                        running={gcArtifactRuleExist && !!gcArtifactRule.is_running}
                        lastRun={
                          gcArtifactRuleExist && gcArtifactLatestRunner.started_at != undefined
                            ? gcArtifactLatestRunner.started_at
                            : "-"
                        }
                        nextRun={
                          gcArtifactRuleExist &&
                          gcArtifactRule.cron_enabled &&
                          gcArtifactRule.cron_next_trigger != undefined
                            ? gcArtifactRule.cron_next_trigger
                            : "-"
                        }
                        onOpen={
                          gcArtifactRuleExist
                            ? () =>
                                navigate(
                                  `/namespaces/${namespace}/tasks/gc-artifact?namespace_id=${namespaceId}`,
                                )
                            : undefined
                        }
                        onUpdate={() => {
                          setGcArtifactRuleRetentionDays(
                            gcArtifactRuleExist ? gcArtifactRule.retention_day : 0,
                          );
                          setGcArtifactCronEnabled(
                            gcArtifactRuleExist ? gcArtifactRule.cron_enabled : false,
                          );
                          setGcArtifactRuleCronRule(
                            gcArtifactRuleExist ? (gcArtifactRule.cron_rule ?? "") : "",
                          );
                          setGcArtifactRuleConfigModal(true);
                        }}
                        onRun={createGcArtifactRunner}
                        runDisabled={!gcArtifactRuleExist}
                      />
                    </>
                  )}
                  {isSettings && (
                    <TaskRow
                      title="Garbage collect the blobs"
                      running={gcBlobRuleExist && !!gcBlobRule.is_running}
                      lastRun={
                        gcBlobRuleExist && gcBlobLatestRunner.started_at != undefined
                          ? gcBlobLatestRunner.started_at
                          : "-"
                      }
                      nextRun={
                        gcBlobRuleExist &&
                        gcBlobRule.cron_enabled &&
                        gcBlobRule.cron_next_trigger != undefined
                          ? gcBlobRule.cron_next_trigger
                          : "-"
                      }
                      onOpen={
                        gcBlobRuleExist
                          ? () => navigate(`/settings/tasks/gc-blob?namespace_id=${namespaceId}`)
                          : undefined
                      }
                      onUpdate={() => {
                        setGcBlobRuleRetentionDays(gcBlobRuleExist ? gcBlobRule.retention_day : 3);
                        setGcBlobRuleCronEnabled(gcBlobRuleExist ? gcBlobRule.cron_enabled : false);
                        setGcBlobRuleCronRule(gcBlobRuleExist ? (gcBlobRule.cron_rule ?? "") : "");
                        setGcBlobRuleConfigModal(true);
                      }}
                      onRun={createGcBlobRunner}
                      runDisabled={!gcBlobRuleExist}
                    />
                  )}
                </TableBody>
              </Table>
            </div>
          </div>
        </div>
      </div>
      <Dialog open={gcBlobRuleConfigModal} onOpenChange={setGcBlobRuleConfigModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogTitle className="border-b pb-4">Garbage collect blob config</DialogTitle>
          <div className="flex flex-col gap-0 mt-4">
            <div className="grid grid-cols-6 gap-4">
              <div className="col-span-2 flex flex-row">
                <FieldInfoLabel
                  required
                  hint="Retention the blob for specific days, 0 means delete immediately, available 0-180."
                >
                  Retention Days:
                </FieldInfoLabel>
              </div>
              <div className="col-span-4">
                <div className="relative">
                  <Input
                    type="text"
                    id="namespace_count_limit"
                    name="namespace_count_limit"
                    placeholder="0 means no limit"
                    className={
                      gcBlobRuleRetentionDaysValid
                        ? undefined
                        : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                    }
                    value={gcBlobRuleRetentionDays}
                    onChange={(e) =>
                      setGcBlobRuleRetentionDays(
                        Number.isNaN(parseInt(e.target.value)) ? "" : parseInt(e.target.value),
                      )
                    }
                  />
                  {gcBlobRuleRetentionDaysValid ? null : (
                    <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                      <svg
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        strokeWidth={1.5}
                        stroke="currentColor"
                        className="size-5 text-red-500"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                        />
                      </svg>
                    </div>
                  )}
                </div>
              </div>
            </div>
            <div className="grid grid-cols-6 gap-4">
              <div className="col-span-2"></div>
              <div className="col-span-4">
                {gcBlobRuleRetentionDaysValid ? null : (
                  <p className="mt-1 text-xs text-red-600">
                    <span>Not a valid retention days limit, available 0-180.</span>
                  </p>
                )}
              </div>
            </div>
            <div className="grid grid-cols-6 gap-4 mt-4">
              <div className="col-span-2 flex flex-row">
                <FieldInfoLabel required>Cron Enabled:</FieldInfoLabel>
              </div>
              <div className="col-span-4">
                <div className="mt-0.5 flex flex-row items-center h-9">
                  <label className="relative inline-flex items-center cursor-pointer">
                    <input
                      type="checkbox"
                      checked={gcBlobRuleCronEnabled}
                      className="sr-only peer"
                      onChange={(e) => {
                        setGcBlobRuleCronEnabled(e.target.checked);
                      }}
                    />
                    <div className="w-11 h-6 bg-gray-200 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-ring rounded-full peer dark:bg-gray-700 peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:border-gray-300 after:border after:rounded-full after:size-5 after:transition-all dark:border-gray-600 peer-checked:bg-primary peer-checked:after:bg-primary-foreground"></div>
                  </label>
                </div>
              </div>
            </div>
            {!gcBlobRuleCronEnabled ? null : (
              <>
                <div className="grid grid-cols-6 gap-4 mt-4">
                  <div className="col-span-2 flex flex-row">
                    <FieldInfoLabel required hint="'0 0 * * 6' means run at 00:00 every Saturday.">
                      Cron Rule:
                    </FieldInfoLabel>
                  </div>

                  <div className="col-span-4">
                    <div className="relative">
                      <Input
                        type="text"
                        id="gc_repository_cron_rule"
                        name="gc_repository_cron_rule"
                        placeholder="cron rule"
                        className={
                          gcBlobRuleCronRuleValid
                            ? undefined
                            : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                        }
                        value={gcBlobRuleCronRule}
                        onChange={(e) => setGcBlobRuleCronRule(e.target.value)}
                      />
                      {gcBlobRuleCronRuleValid ? null : (
                        <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                          <svg
                            xmlns="http://www.w3.org/2000/svg"
                            fill="none"
                            viewBox="0 0 24 24"
                            strokeWidth={1.5}
                            stroke="currentColor"
                            className="size-5 text-red-500"
                          >
                            <path
                              strokeLinecap="round"
                              strokeLinejoin="round"
                              d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                            />
                          </svg>
                        </div>
                      )}
                    </div>
                  </div>
                </div>
                <div className="grid grid-cols-6 gap-4">
                  <div className="col-span-2"></div>
                  <div className="col-span-4">
                    {!gcBlobRuleCronRuleValid ? (
                      <p className="mt-1 text-xs text-red-600">
                        <span>Not a valid cron rule, you can try '0 0 * * 6'.</span>
                      </p>
                    ) : gcBlobRuleCronRule == "" ? null : (
                      <p className="mt-1 text-xs text-muted-foreground">
                        <span>Next run at '{gcBlobRuleCronRuleNextRunAt}'.</span>
                      </p>
                    )}
                  </div>
                </div>
              </>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setGcBlobRuleConfigModal(false)}>
              Cancel
            </Button>
            <Button onClick={() => createOrUpdateGcBlob()}>
              {gcBlobRuleExist ? "Update" : "Create"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={gcRepositoryRuleConfigModal} onOpenChange={setGcRepositoryRuleConfigModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogTitle className="border-b pb-4">
            Garbage collect empty repository config
          </DialogTitle>
          <div className="flex flex-col gap-0 mt-4">
            <div className="grid grid-cols-6 gap-4">
              <div className="col-span-2 flex flex-row">
                <FieldInfoLabel
                  required
                  hint="Retention the empty repository for specific days, 0 means delete immediately, available 0-180."
                >
                  Retention Days:
                </FieldInfoLabel>
              </div>
              <div className="col-span-4">
                <div className="relative">
                  <Input
                    type="text"
                    id="namespace_count_limit"
                    name="namespace_count_limit"
                    placeholder="0 means no limit"
                    className={
                      gcRepositoryRuleRetentionDaysValid
                        ? undefined
                        : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                    }
                    value={gcRepositoryRuleRetentionDays}
                    onChange={(e) =>
                      setGcRepositoryRuleRetentionDays(
                        Number.isNaN(parseInt(e.target.value)) ? "" : parseInt(e.target.value),
                      )
                    }
                  />
                  {gcRepositoryRuleRetentionDaysValid ? null : (
                    <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                      <svg
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        strokeWidth={1.5}
                        stroke="currentColor"
                        className="size-5 text-red-500"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                        />
                      </svg>
                    </div>
                  )}
                </div>
              </div>
            </div>
            <div className="grid grid-cols-6 gap-4">
              <div className="col-span-2"></div>
              <div className="col-span-4">
                {gcRepositoryRuleRetentionDaysValid ? null : (
                  <p className="mt-1 text-xs text-red-600">
                    <span>Not a valid retention days limit, available 0-180.</span>
                  </p>
                )}
              </div>
            </div>
            <div className="grid grid-cols-6 gap-4 mt-4">
              <div className="col-span-2 flex flex-row">
                <FieldInfoLabel required>Cron Enabled:</FieldInfoLabel>
              </div>
              <div className="col-span-4">
                <div className="mt-0.5 flex flex-row items-center h-9">
                  <label className="relative inline-flex items-center cursor-pointer">
                    <input
                      type="checkbox"
                      checked={gcRepositoryRuleCronEnabled}
                      className="sr-only peer"
                      onChange={(e) => {
                        setGcRepositoryRuleCronEnabled(e.target.checked);
                      }}
                    />
                    <div className="w-11 h-6 bg-gray-200 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-ring rounded-full peer dark:bg-gray-700 peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:border-gray-300 after:border after:rounded-full after:size-5 after:transition-all dark:border-gray-600 peer-checked:bg-primary peer-checked:after:bg-primary-foreground"></div>
                  </label>
                </div>
              </div>
            </div>
            {!gcRepositoryRuleCronEnabled ? null : (
              <>
                <div className="grid grid-cols-6 gap-4 mt-4">
                  <div className="col-span-2 flex flex-row">
                    <FieldInfoLabel required hint="'0 0 * * 6' means run at 00:00 every Saturday.">
                      Cron Rule:
                    </FieldInfoLabel>
                  </div>

                  <div className="col-span-4">
                    <div className="relative">
                      <Input
                        type="text"
                        id="gc_repository_cron_rule"
                        name="gc_repository_cron_rule"
                        placeholder="cron rule"
                        className={
                          gcRepositoryRuleCronRuleValid
                            ? undefined
                            : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                        }
                        value={gcRepositoryRuleCronRule}
                        onChange={(e) => setGcRepositoryRuleCronRule(e.target.value)}
                      />
                      {gcRepositoryRuleCronRuleValid ? null : (
                        <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                          <svg
                            xmlns="http://www.w3.org/2000/svg"
                            fill="none"
                            viewBox="0 0 24 24"
                            strokeWidth={1.5}
                            stroke="currentColor"
                            className="size-5 text-red-500"
                          >
                            <path
                              strokeLinecap="round"
                              strokeLinejoin="round"
                              d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                            />
                          </svg>
                        </div>
                      )}
                    </div>
                  </div>
                </div>
                <div className="grid grid-cols-6 gap-4">
                  <div className="col-span-2"></div>
                  <div className="col-span-4">
                    {!gcRepositoryRuleCronRuleValid ? (
                      <p className="mt-1 text-xs text-red-600">
                        <span>Not a valid cron rule, you can try '0 0 * * 6'.</span>
                      </p>
                    ) : gcRepositoryRuleCronRule == "" ? null : (
                      <p className="mt-1 text-xs text-muted-foreground">
                        <span>Next run at '{gcRepositoryRuleCronRuleNextRunAt}'.</span>
                      </p>
                    )}
                  </div>
                </div>
              </>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setGcRepositoryRuleConfigModal(false)}>
              Cancel
            </Button>
            <Button onClick={() => createOrUpdateGcRepository()}>
              {gcRepositoryRuleExist ? "Update" : "Create"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={gcArtifactRuleConfigModal} onOpenChange={setGcArtifactRuleConfigModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogTitle className="border-b pb-4">Garbage collect artifact config</DialogTitle>
          <div className="flex flex-col gap-0 mt-4">
            <div className="grid grid-cols-6 gap-4">
              <div className="col-span-2 flex flex-row">
                <FieldInfoLabel
                  required
                  hint="Retention the artifact for specific days, 0 means delete immediately, available 0-180."
                >
                  Retention Days:
                </FieldInfoLabel>
              </div>
              <div className="col-span-4">
                <div className="relative">
                  <Input
                    type="text"
                    id="gcArtifactRetentionDays"
                    name="gcArtifactRetentionDays"
                    placeholder="0 means no limit"
                    className={
                      gcArtifactRuleRetentionDaysValid
                        ? undefined
                        : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                    }
                    value={gcArtifactRuleRetentionDays}
                    onChange={(e) =>
                      setGcArtifactRuleRetentionDays(
                        Number.isNaN(parseInt(e.target.value)) ? "" : parseInt(e.target.value),
                      )
                    }
                  />
                  {gcArtifactRuleRetentionDaysValid ? null : (
                    <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                      <svg
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        strokeWidth={1.5}
                        stroke="currentColor"
                        className="size-5 text-red-500"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                        />
                      </svg>
                    </div>
                  )}
                </div>
              </div>
            </div>
            <div className="grid grid-cols-6 gap-4">
              <div className="col-span-2"></div>
              <div className="col-span-4">
                {gcArtifactRuleRetentionDaysValid ? null : (
                  <p className="mt-1 text-xs text-red-600">
                    <span>Not a valid retention days limit, available 0-180.</span>
                  </p>
                )}
              </div>
            </div>
            <div className="grid grid-cols-6 gap-4 mt-4">
              <div className="col-span-2 flex flex-row">
                <FieldInfoLabel required>Cron Enabled:</FieldInfoLabel>
              </div>
              <div className="col-span-4">
                <div className="mt-0.5 flex flex-row items-center h-9">
                  <label className="relative inline-flex items-center cursor-pointer">
                    <input
                      type="checkbox"
                      checked={gcArtifactCronEnabled}
                      className="sr-only peer"
                      onChange={(e) => {
                        setGcArtifactCronEnabled(e.target.checked);
                      }}
                    />
                    <div className="w-11 h-6 bg-gray-200 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-ring rounded-full peer dark:bg-gray-700 peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:border-gray-300 after:border after:rounded-full after:size-5 after:transition-all dark:border-gray-600 peer-checked:bg-primary peer-checked:after:bg-primary-foreground"></div>
                  </label>
                </div>
              </div>
            </div>
            {!gcArtifactCronEnabled ? null : (
              <>
                <div className="grid grid-cols-6 gap-4 mt-4">
                  <div className="col-span-2 flex flex-row">
                    <FieldInfoLabel required hint="'0 0 * * 6' means run at 00:00 every Saturday.">
                      Cron Rule:
                    </FieldInfoLabel>
                  </div>
                  <div className="col-span-4">
                    <div className="relative">
                      <Input
                        type="text"
                        id="gc_repository_cron_rule"
                        name="gc_repository_cron_rule"
                        placeholder="cron rule"
                        className={
                          gcArtifactRuleCronRuleValid
                            ? undefined
                            : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                        }
                        value={gcArtifactRuleCronRule}
                        onChange={(e) => setGcArtifactRuleCronRule(e.target.value)}
                      />
                      {gcArtifactRuleCronRuleValid ? null : (
                        <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                          <svg
                            xmlns="http://www.w3.org/2000/svg"
                            fill="none"
                            viewBox="0 0 24 24"
                            strokeWidth={1.5}
                            stroke="currentColor"
                            className="size-5 text-red-500"
                          >
                            <path
                              strokeLinecap="round"
                              strokeLinejoin="round"
                              d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                            />
                          </svg>
                        </div>
                      )}
                    </div>
                  </div>
                </div>
                <div className="grid grid-cols-6 gap-4">
                  <div className="col-span-2"></div>
                  <div className="col-span-4">
                    {!gcArtifactRuleCronRuleValid ? (
                      <p className="mt-1 text-xs text-red-600">
                        <span>Not a valid cron rule, you can try '0 0 * * 6'.</span>
                      </p>
                    ) : gcArtifactRuleCronRule == "" ? null : (
                      <p className="mt-1 text-xs text-muted-foreground">
                        <span>Next run at '{gcArtifactRuleCronRuleNextRunAt}'.</span>
                      </p>
                    )}
                  </div>
                </div>
              </>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setGcArtifactRuleConfigModal(false)}>
              Cancel
            </Button>
            <Button onClick={() => createOrUpdateGcArtifact()}>
              {gcArtifactRuleExist ? "Update" : "Create"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={gcTagRuleConfigModal} onOpenChange={setGcTagRuleConfigModal}>
        <DialogContent className="sm:max-w-lg">
          <DialogTitle className="border-b pb-4">Garbage collect tag config</DialogTitle>
          <div className="flex flex-col gap-0 mt-4">
            <div className="grid grid-cols-8 gap-4">
              <div className="col-span-3 flex flex-row">
                <FieldInfoLabel
                  required
                  hint="Retention the tag for specific days or quantity, available 1-180."
                >
                  Retention Amount:
                </FieldInfoLabel>
              </div>
              <div className="col-span-2">
                <Select
                  value={gcTagRuleRetentionType}
                  onValueChange={(source) => {
                    if (source) setGcTagRuleRetentionType(source);
                  }}
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {retentionAmountType.map((source) => (
                      <SelectItem key={source.name} value={source.name}>
                        {source.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="col-span-3">
                <div className="relative">
                  <Input
                    type="text"
                    id="namespace_count_limit"
                    name="namespace_count_limit"
                    placeholder="0 means no limit"
                    className={
                      gcTagRuleRetentionAmountValid
                        ? undefined
                        : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                    }
                    value={gcTagRuleRetentionAmount}
                    onChange={(e) =>
                      setGcTagRuleRetentionAmount(
                        Number.isNaN(parseInt(e.target.value)) ? "" : parseInt(e.target.value),
                      )
                    }
                  />
                  {gcTagRuleRetentionAmountValid ? null : (
                    <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                      <svg
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        strokeWidth={1.5}
                        stroke="currentColor"
                        className="size-5 text-red-500"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                        />
                      </svg>
                    </div>
                  )}
                </div>
              </div>
            </div>
            <div className="grid grid-cols-8 gap-4">
              <div className="col-span-3"></div>
              <div className="col-span-2"></div>
              <div className="col-span-3">
                {gcTagRuleRetentionAmountValid ? null : (
                  <p className="mt-1 text-xs text-red-600">
                    <span>Not a valid retention amount, available 1-180.</span>
                  </p>
                )}
              </div>
            </div>
            <div className="grid grid-cols-8 mt-4 gap-4">
              <div className="col-span-3 flex flex-row">
                <FieldInfoLabel hint="Retention the tag for specific regexp, please try 'v.*'.">
                  Retention Regex:
                </FieldInfoLabel>
              </div>
              <div className="col-span-5">
                <div className="relative">
                  <Input
                    type="text"
                    id="namespace_count_limit"
                    name="namespace_count_limit"
                    placeholder="regexp"
                    className={
                      gcTagRuleRetentionPatternValid
                        ? undefined
                        : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                    }
                    value={gcTagRuleRetentionPattern}
                    onChange={(e) => setGcTagRuleRetentionPattern(e.target.value)}
                  />
                  {gcTagRuleRetentionPatternValid ? null : (
                    <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                      <svg
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        strokeWidth={1.5}
                        stroke="currentColor"
                        className="size-5 text-red-500"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                        />
                      </svg>
                    </div>
                  )}
                </div>
              </div>
            </div>
            <div className="grid grid-cols-8 gap-4">
              <div className="col-span-3"></div>
              <div className="col-span-5">
                {gcTagRuleRetentionPatternValid ? null : (
                  <p className="mt-1 text-xs text-red-600">
                    <span>Not a valid regex, you can try 'v.*'.</span>
                  </p>
                )}
              </div>
            </div>
            <div className="grid grid-cols-8 mt-4 gap-4">
              <div className="col-span-3 flex flex-row">
                <FieldInfoLabel required>Cron Enabled:</FieldInfoLabel>
              </div>
              <div className="col-span-5">
                <div className="mt-0.5 flex flex-row items-center h-9">
                  <label className="relative inline-flex items-center cursor-pointer">
                    <input
                      type="checkbox"
                      checked={gcTagRuleCronEnabled}
                      className="sr-only peer"
                      onChange={(e) => {
                        setGcTagRuleCronEnabled(e.target.checked);
                      }}
                    />
                    <div className="w-11 h-6 bg-gray-200 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-ring rounded-full peer dark:bg-gray-700 peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:border-gray-300 after:border after:rounded-full after:size-5 after:transition-all dark:border-gray-600 peer-checked:bg-primary peer-checked:after:bg-primary-foreground"></div>
                  </label>
                </div>
              </div>
            </div>
            {!gcTagRuleCronEnabled ? null : (
              <>
                <div className="grid grid-cols-8 gap-4 mt-4">
                  <div className="col-span-3 flex flex-row">
                    <FieldInfoLabel required hint="'0 0 * * 6' means run at 00:00 every Saturday.">
                      Cron Rule:
                    </FieldInfoLabel>
                  </div>
                  <div className="col-span-5">
                    <div className="relative">
                      <Input
                        type="text"
                        id="gc_repository_cron_rule"
                        name="gc_repository_cron_rule"
                        placeholder="cron rule"
                        className={
                          gcTagRuleCronRuleValid
                            ? undefined
                            : "border-destructive pr-10 focus-visible:border-destructive focus-visible:ring-destructive/20"
                        }
                        value={gcTagRuleCronRule}
                        onChange={(e) => setGcTagRuleCronRule(e.target.value)}
                      />
                      {gcTagRuleCronRuleValid ? null : (
                        <div className="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3">
                          <svg
                            xmlns="http://www.w3.org/2000/svg"
                            fill="none"
                            viewBox="0 0 24 24"
                            strokeWidth={1.5}
                            stroke="currentColor"
                            className="size-5 text-red-500"
                          >
                            <path
                              strokeLinecap="round"
                              strokeLinejoin="round"
                              d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"
                            />
                          </svg>
                        </div>
                      )}
                    </div>
                  </div>
                </div>
                <div className="grid grid-cols-8 gap-4">
                  <div className="col-span-3"></div>
                  <div className="col-span-5">
                    {!gcTagRuleCronRuleValid ? (
                      <p className="mt-1 text-xs text-red-600">
                        <span>Not a valid cron rule, you can try '0 0 * * 6'.</span>
                      </p>
                    ) : gcTagRuleCronRule == "" ? null : (
                      <p className="mt-1 text-xs text-muted-foreground">
                        <span>Next run at '{gcTagRuleCronRuleNextRunAt}'.</span>
                      </p>
                    )}
                  </div>
                </div>
              </>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setGcTagRuleConfigModal(false)}>
              Cancel
            </Button>
            <Button onClick={() => createOrUpdateGcTag()}>
              {gcTagRuleExist ? "Update" : "Create"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Fragment>
  );
}
