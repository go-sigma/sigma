/**
 * Copyright 2026 sigma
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
import { useEffect, useState, type ReactNode } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useNavigate } from "react-router-dom";

import Notification from "@/components/Notification";
import PasswordInput from "@/components/PasswordInput";
import SigmaSvg from "@/components/svg/sigma";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldError, FieldGroup, FieldLabel, FieldSeparator } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { useTranslation } from "@/i18n/useTranslation";
import {
  IEndpoint,
  IHTTPError,
  IOauth2ClientID,
  ISystemConfig,
  IUserLoginResponse,
  IUserSelf,
} from "@/interfaces";
import { UserRole } from "@/interfaces/enums";
import { cn } from "@/lib/utils";
import { clearSession, resetSessionExpired } from "@/utils/session";

export default function Login({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loginError, setLoginError] = useState("");
  // mustChangePassword flips the card when the account still uses its generated password.
  const [mustChangePassword, setMustChangePassword] = useState(false);
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const login = (user: string, secret: string, anonymous?: boolean) => {
    let headers: { [key: string]: any } = {
      Authorization: "Basic " + btoa(user + ":" + secret),
    };
    if (anonymous) {
      headers = {};
    }
    let url = localServer + `/api/v1/users/login`;
    axios
      .post(url, {}, { headers })
      .then((response) => {
        if (response?.status === 200) {
          const resp = response.data as IUserLoginResponse;
          localStorage.setItem("token", resp.token);
          localStorage.setItem("refresh_token", resp.refresh_token);
          localStorage.setItem("username", resp.username);
          localStorage.setItem("email", resp.email);
          resetSessionExpired();
          if (resp.password_change_required) {
            setMustChangePassword(true);
            return;
          }
          navigate(resp.username === "sigma-anonymous" ? "/namespaces" : "/home");
        } else {
          if (response?.status === 401) {
            setLoginError(t("login.invalidCredentials"));
            return;
          }
          const errorcode = response.data as IHTTPError;
          Notification({
            level: "warning",
            title: errorcode.title,
            message: errorcode.description,
          });
        }
      })
      .catch((err) => {
        if (err.response?.status === 401) {
          setLoginError(t("login.invalidCredentials"));
          return;
        }
        const errorcode = err.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  };

  const changePassword = () => {
    if (newPassword === "") {
      return;
    }
    if (newPassword !== confirmPassword) {
      Notification({ level: "warning", title: t("login.passwordMismatch"), message: "" });
      return;
    }
    axios
      .post(localServer + "/api/v1/validators/password", { password: newPassword })
      .then((response) => {
        if (response?.status !== 204) {
          Notification({ level: "warning", title: t("login.passwordTooWeak"), message: "" });
          return;
        }
        axios
          .put(localServer + "/api/v1/users/self/reset-password", {
            current_password: password,
            password: newPassword,
          })
          .then((updateResponse) => {
            if (updateResponse?.status !== 204) {
              const errorcode = updateResponse?.data as IHTTPError;
              Notification({
                level: "warning",
                title: errorcode?.title,
                message: errorcode?.description,
              });
              return;
            }
            clearSession();
            setMustChangePassword(false);
            setNewPassword("");
            setConfirmPassword("");
            Notification({ level: "success", title: t("login.passwordChanged"), message: "" });
          })
          .catch((err) => {
            const errorcode = err.response?.data as IHTTPError;
            Notification({
              level: "warning",
              title: errorcode?.title,
              message: errorcode?.description,
            });
          });
      })
      .catch((err) => {
        const errorcode = err.response?.data as IHTTPError;
        Notification({
          level: "warning",
          title: errorcode?.title,
          message: errorcode?.description,
        });
      });
  };

  const [endpoint, setEndpoint] = useState("");

  useEffect(() => {
    axios
      .get(localServer + `/api/v1/systems/endpoint`)
      .then((response) => {
        if (response.status === 200) {
          setEndpoint((response.data as IEndpoint).endpoint);
        }
      })
      .catch(() => {});
  }, [localServer]);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/users/self")
      .then((response) => {
        if (response !== undefined && response.status === 200) {
          const user = response.data as IUserSelf;
          if (user.role !== UserRole.Anonymous) {
            navigate("/home");
          }
        }
      })
      .catch(() => {});
  }, [localServer, navigate]);

  const [config, setConfig] = useState<ISystemConfig>({
    daemon: { builder: true },
    anonymous: false,
    oauth2: { github: false, gitlab: false },
  } as ISystemConfig);

  useEffect(() => {
    axios
      .get(localServer + "/api/v1/systems/config")
      .then((response) => {
        if (response?.status === 200) {
          setConfig(response.data as ISystemConfig);
        }
      })
      .catch(() => {});
  }, [localServer]);

  const oauthButtons: Array<{ key: string; element: ReactNode }> = [];
  if (config.oauth2.github) {
    oauthButtons.push({
      key: "github",
      element: <GitHubButton localServer={localServer} endpoint={endpoint} />,
    });
  }
  if (config.oauth2.gitlab) {
    oauthButtons.push({
      key: "gitlab",
      element: <GitLabButton localServer={localServer} endpoint={endpoint} />,
    });
  }

  return (
    <>
      <HelmetProvider>
        <Helmet>
          <title>{t("login.title")}</title>
        </Helmet>
      </HelmetProvider>
      <div className="flex min-h-svh w-full items-center justify-center p-6 md:p-10">
        <div className="flex w-full max-w-sm flex-col gap-6 pb-28">
          <div className="flex items-center gap-4 self-center font-medium">
            <span className="flex size-20 items-center justify-center [&>svg]:size-20">
              <SigmaSvg />
            </span>
            <span className="text-3xl">sigma</span>
          </div>
          <div className="perspective-[1600px]">
            <div
              className={cn(
                "relative transition-transform duration-700 ease-in-out transform-3d",
                mustChangePassword && "transform-[rotateY(180deg)]",
              )}
            >
              <Card
                className={cn(
                  "gap-0 py-0 backface-hidden",
                  mustChangePassword ? "pointer-events-none absolute inset-0" : "relative",
                )}
              >
                <CardHeader className="border-b border-border px-6 py-4 [.border-b]:pb-4">
                  <CardTitle className="text-center text-base leading-[100%]">
                    {t("common.login")}
                  </CardTitle>
                </CardHeader>
                <CardContent className="py-5">
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      login(username, password);
                    }}
                  >
                    <FieldGroup>
                      <Field>
                        <FieldLabel htmlFor="username">{t("common.username")}</FieldLabel>
                        <Input
                          id="username"
                          type="text"
                          value={username}
                          aria-invalid={loginError ? true : undefined}
                          onChange={(e) => {
                            setUsername(e.target.value);
                            setLoginError("");
                          }}
                        />
                        {loginError && <FieldError>{loginError}</FieldError>}
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="password">{t("common.password")}</FieldLabel>
                        <PasswordInput
                          id="password"
                          autoComplete="current-password"
                          value={password}
                          onChange={(e) => {
                            setPassword(e.target.value);
                            setLoginError("");
                          }}
                        />
                      </Field>
                      <Field className="gap-4">
                        <Button type="submit">{t("common.signIn")}</Button>
                        {config.anonymous && (
                          <Button
                            variant="outline"
                            type="button"
                            onClick={() => login("", "", true)}
                          >
                            {t("login.anonymous")}
                          </Button>
                        )}
                      </Field>
                      {oauthButtons.length > 0 && (
                        <>
                          <FieldSeparator className="*:data-[slot=field-separator-content]:bg-card">
                            {t("login.continueWith")}
                          </FieldSeparator>
                          <Field
                            className={cn(
                              "grid gap-3",
                              oauthButtons.length === 1
                                ? "grid-cols-1"
                                : oauthButtons.length % 3 === 0
                                  ? "grid-cols-3"
                                  : oauthButtons.length % 2 === 0
                                    ? "grid-cols-2"
                                    : "grid-cols-3",
                            )}
                          >
                            {oauthButtons.map((item) => (
                              <div key={item.key}>{item.element}</div>
                            ))}
                          </Field>
                        </>
                      )}
                    </FieldGroup>
                  </form>
                </CardContent>
              </Card>

              <Card
                className={cn(
                  "gap-0 py-0 backface-hidden transform-[rotateY(180deg)]",
                  mustChangePassword ? "relative" : "pointer-events-none absolute inset-0",
                )}
              >
                <CardHeader className="border-b border-border px-6 py-4 [.border-b]:pb-4">
                  <CardTitle className="text-center text-base leading-[100%]">
                    {t("login.firstLoginTitle")}
                  </CardTitle>
                </CardHeader>
                <CardContent className="py-5">
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      changePassword();
                    }}
                  >
                    <FieldGroup>
                      <Field>
                        <FieldLabel htmlFor="new-password">{t("login.newPassword")}</FieldLabel>
                        <PasswordInput
                          id="new-password"
                          autoComplete="new-password"
                          value={newPassword}
                          onChange={(e) => setNewPassword(e.target.value)}
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="confirm-password">
                          {t("login.confirmPassword")}
                        </FieldLabel>
                        <PasswordInput
                          id="confirm-password"
                          autoComplete="new-password"
                          value={confirmPassword}
                          onChange={(e) => setConfirmPassword(e.target.value)}
                        />
                      </Field>
                      <Field>
                        <Button type="submit">{t("login.changePassword")}</Button>
                      </Field>
                    </FieldGroup>
                  </form>
                </CardContent>
              </Card>
            </div>
          </div>
        </div>
      </div>
    </>
  );
}

function GitHubButton({ localServer, endpoint }: { localServer: string; endpoint: string }) {
  const [clientID, setClientID] = useState("");
  const [state, setState] = useState("");

  useEffect(() => {
    axios
      .get(`${localServer}/api/v1/oauth2/github/client_id`)
      .then((response) => {
        if (response.status == 200) {
          const data = response.data as IOauth2ClientID;
          setClientID(data.client_id);
          setState(data.state);
        }
      })
      .catch(() => {});
  }, [localServer]);

  return (
    <Button
      variant="outline"
      className="w-full"
      nativeButton={false}
      render={
        <a
          href={`https://github.com/login/oauth/authorize?client_id=${clientID}&redirect_uri=${encodeURIComponent(`${endpoint}/api/v1/oauth2/github/redirect_callback?endpoint=${encodeURIComponent(location.protocol + "//" + location.host)}`)}&scope=repo&state=${encodeURIComponent(state)}`}
        />
      }
    >
      <svg className="size-5" aria-hidden="true" fill="currentColor" viewBox="0 0 20 20">
        <path
          fillRule="evenodd"
          d="M10 0C4.477 0 0 4.484 0 10.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0110 4.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.203 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.942.359.31.678.921.678 1.856 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0020 10.017C20 4.484 15.522 0 10 0z"
          clipRule="evenodd"
        />
      </svg>
      <span className="sr-only">GitHub</span>
    </Button>
  );
}

function GitLabButton({ localServer, endpoint }: { localServer: string; endpoint: string }) {
  const [clientID, setClientID] = useState("");
  const [state, setState] = useState("");

  useEffect(() => {
    axios
      .get(`${localServer}/api/v1/oauth2/gitlab/client_id`)
      .then((response) => {
        if (response.status == 200) {
          const data = response.data as IOauth2ClientID;
          setClientID(data.client_id);
          setState(data.state);
        }
      })
      .catch(() => {});
  }, [localServer]);

  return (
    <Button
      variant="outline"
      className="w-full"
      nativeButton={false}
      render={
        <a
          href={`https://gitlab.com/oauth/authorize?client_id=${clientID}&redirect_uri=${encodeURIComponent(`${endpoint}/api/v1/oauth2/gitlab/redirect_callback?endpoint=${encodeURIComponent(location.protocol + "//" + location.host)}`)}&response_type=code&scope=read_repository+read_user+api+read_api&state=${encodeURIComponent(state)}`}
        />
      }
    >
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="90 90 210 210" className="size-5">
        <g>
          <path
            className="fill-[#e24329]"
            d="M282.83,170.73l-.27-.69-26.14-68.22a6.81,6.81,0,0,0-2.69-3.24,7,7,0,0,0-8,.43,7,7,0,0,0-2.32,3.52l-17.65,54H154.29l-17.65-54A6.86,6.86,0,0,0,134.32,99a7,7,0,0,0-8-.43,6.87,6.87,0,0,0-2.69,3.24L97.44,170l-.26.69a48.54,48.54,0,0,0,16.1,56.1l.09.07.24.17,39.82,29.82,19.7,14.91,12,9.06a8.07,8.07,0,0,0,9.76,0l12-9.06,19.7-14.91,40.06-30,.1-.08A48.56,48.56,0,0,0,282.83,170.73Z"
          />
          <path
            className="fill-[#fc6d26]"
            d="M282.83,170.73l-.27-.69a88.3,88.3,0,0,0-35.15,15.8L190,229.25c19.55,14.79,36.57,27.64,36.57,27.64l40.06-30,.1-.08A48.56,48.56,0,0,0,282.83,170.73Z"
          />
          <path
            className="fill-[#fca326]"
            d="M153.43,256.89l19.7,14.91,12,9.06a8.07,8.07,0,0,0,9.76,0l12-9.06,19.7-14.91S209.55,244,190,229.25C170.45,244,153.43,256.89,153.43,256.89Z"
          />
          <path
            className="fill-[#fc6d26]"
            d="M132.58,185.84A88.19,88.19,0,0,0,97.44,170l-.26.69a48.54,48.54,0,0,0,16.1,56.1l.09.07.24.17,39.82,29.82s17-12.85,36.57-27.64Z"
          />
        </g>
      </svg>
      <span className="sr-only">GitLab</span>
    </Button>
  );
}
