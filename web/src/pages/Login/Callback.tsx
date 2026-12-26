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
import { useEffect, useState } from "react";
import { Helmet, HelmetProvider } from "react-helmet-async";
import { useParams, useSearchParams } from "react-router-dom";

import "./index.css";
import Toast from "@/components/Notification";
import { useTranslation } from "@/i18n/useTranslation";
import { IHTTPError, IUserLoginResponse } from "@/interfaces";

export default function ({ localServer }: { localServer: string }) {
  const { t } = useTranslation();
  const { provider } = useParams<{ provider: string }>();
  const [searchParams] = useSearchParams();
  const code = searchParams.get("code");
  const state = searchParams.get("state") || "";

  const [requestDone, setRequestDone] = useState(false);
  const [success, setSuccess] = useState(true);

  useEffect(() => {
    if (code == "") {
      return;
    }

    const params = new URLSearchParams({
      code,
      state,
      endpoint: `${location.protocol}//${location.host}`,
    });
    let url = localServer + `/api/v1/oauth2/${provider}/callback?${params.toString()}`;
    axios
      .get(url)
      .then((response) => {
        if (response.status === 200) {
          let resp = response.data as IUserLoginResponse;
          localStorage.setItem("token", resp.token);
          localStorage.setItem("refresh_token", resp.refresh_token);
          localStorage.setItem("username", resp.username);
          localStorage.setItem("email", resp.email);
          setSuccess(true);
          setTimeout(() => {
            setRequestDone(true);
            window.location.assign("/#/home");
          }, 500);
        } else {
          const token = localStorage.getItem("token");
          if (token !== "") {
            axios
              .get(localServer + "/api/v1/users/self")
              .then((resp) => {
                if (resp.status === 200) {
                  setSuccess(true);
                  setTimeout(() => {
                    setRequestDone(true);
                    window.location.assign("/#/home");
                  }, 500);
                } else {
                  const errorcode = resp.data as IHTTPError;
                  Toast({
                    level: "warning",
                    title: errorcode.title,
                    message: errorcode.description,
                  });
                  setSuccess(false);
                  setTimeout(() => {
                    setRequestDone(true);
                  }, 500);
                }
              })
              .catch((error) => {
                const errorcode = error.response.data as IHTTPError;
                Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
                setSuccess(false);
                setTimeout(() => {
                  setRequestDone(true);
                }, 500);
              });
          } else {
            const errorcode = response.data as IHTTPError;
            Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
            setSuccess(false);
            setTimeout(() => {
              setRequestDone(true);
            }, 500);
          }
        }
      })
      .catch((error) => {
        const token = localStorage.getItem("token");
        if (token !== "") {
          axios
            .get(localServer + "/api/v1/users/self")
            .then((response) => {
              if (response.status === 200) {
                setSuccess(true);
                setTimeout(() => {
                  setRequestDone(true);
                  window.location.assign("/#/home");
                }, 500);
              } else {
                const errorcode = response.data as IHTTPError;
                Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
                setSuccess(false);
                setTimeout(() => {
                  setRequestDone(true);
                }, 500);
              }
            })
            .catch((err) => {
              const errorcode = err.response.data as IHTTPError;
              Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
              setSuccess(false);
              setTimeout(() => {
                setRequestDone(true);
              }, 500);
            });
        } else {
          const errorcode = error.response.data as IHTTPError;
          Toast({ level: "warning", title: errorcode.title, message: errorcode.description });
          setSuccess(false);
          setTimeout(() => {
            setRequestDone(true);
          }, 5000);
        }
      });
  }, [code, localServer, provider, state]);

  return (
    <div className="bg-background min-h-screen flex items-center">
      <HelmetProvider>
        <Helmet>
          <title>{t("login.callbackTitle")}</title>
        </Helmet>
      </HelmetProvider>
      <div className="relative isolate w-full">
        <div
          className="absolute inset-x-0 -top-40 -z-10 transform-gpu overflow-hidden blur-3xl sm:-top-80"
          aria-hidden="true"
        >
          <div
            className="relative left-[calc(50%-11rem)] aspect-1155/678 w-144.5 -translate-x-1/2 rotate-30 bg-linear-to-tr from-[#ff80b5] to-[#9089fc] opacity-30 sm:left-[calc(50%-30rem)] sm:w-288.75"
            style={{
              clipPath:
                "polygon(74.1% 44.1%, 100% 61.6%, 97.5% 26.9%, 85.5% 0.1%, 80.7% 2%, 72.5% 32.5%, 60.2% 62.4%, 52.4% 68.1%, 47.5% 58.3%, 45.2% 34.5%, 27.5% 76.7%, 0.1% 64.9%, 17.9% 100%, 27.6% 76.8%, 76.1% 97.7%, 74.1% 44.1%)",
            }}
          />
        </div>
        {requestDone ? (
          <div className="-mt-80">
            <div className="mx-auto max-w-7xl px-6 lg:px-8">
              <div className="mx-auto max-w-2xl text-center">
                <h1 className="text-5xl font-bold tracking-tight text-gray-800 dark:text-gray-100">
                  {success ? (
                    <span>{t("login.callbackSucceeded")}</span>
                  ) : (
                    <span>{t("login.callbackFailed")}</span>
                  )}
                </h1>
                <div className="mt-10 flex items-center justify-center gap-x-6">
                  {success ? (
                    <div></div>
                  ) : (
                    <button
                      className="rounded-md bg-primary px-3.5 py-2.5 text-sm font-semibold text-primary-foreground shadow-sm hover:bg-primary/80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                      onClick={() => {
                        window.location.assign("/#/login");
                      }}
                    >
                      {t("login.backToLogin")}
                    </button>
                  )}
                </div>
              </div>
            </div>
          </div>
        ) : (
          <div className="lds-spinner">
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
            <div></div>
          </div>
        )}
        <div
          className="absolute inset-x-0 top-[calc(100%-13rem)] -z-10 transform-gpu overflow-hidden blur-3xl sm:top-[calc(100%-30rem)]"
          aria-hidden="true"
        >
          <div
            className="relative left-[calc(50%+3rem)] aspect-1155/678 w-144.5 -translate-x-1/2 bg-linear-to-tr from-[#ff80b5] to-[#9089fc] opacity-30 sm:left-[calc(50%+36rem)] sm:w-288.75"
            style={{
              clipPath:
                "polygon(74.1% 44.1%, 100% 61.6%, 97.5% 26.9%, 85.5% 0.1%, 80.7% 2%, 72.5% 32.5%, 60.2% 62.4%, 52.4% 68.1%, 47.5% 58.3%, 45.2% 34.5%, 27.5% 76.7%, 0.1% 64.9%, 17.9% 100%, 27.6% 76.8%, 76.1% 97.7%, 74.1% 44.1%)",
            }}
          />
        </div>
      </div>
    </div>
  );
}
