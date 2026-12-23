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

import { useCallback, useEffect, useRef, useState } from "react";

import Notification from "@/components/Notification";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { useTranslation } from "@/i18n/useTranslation";

const CROP_SIZE = 320;
const OUTPUT_SIZE = 512;
const MAX_FILE_SIZE = 2 * 1024 * 1024;

type Point = { x: number; y: number };

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

function getImageRect(img: HTMLImageElement, zoom: number, offset: Point) {
  const baseScale = Math.max(CROP_SIZE / img.naturalWidth, CROP_SIZE / img.naturalHeight);
  const scale = baseScale * zoom;
  const width = img.naturalWidth * scale;
  const height = img.naturalHeight * scale;
  const maxX = Math.max(0, (width - CROP_SIZE) / 2);
  const maxY = Math.max(0, (height - CROP_SIZE) / 2);
  return {
    x: (CROP_SIZE - width) / 2 + clamp(offset.x, -maxX, maxX),
    y: (CROP_SIZE - height) / 2 + clamp(offset.y, -maxY, maxY),
    width,
    height,
  };
}

function clampOffset(img: HTMLImageElement, zoom: number, offset: Point): Point {
  const rect = getImageRect(img, zoom, offset);
  return {
    x: rect.x - (CROP_SIZE - rect.width) / 2,
    y: rect.y - (CROP_SIZE - rect.height) / 2,
  };
}

export default function AvatarUpload({
  value,
  fallback,
  onChange,
}: {
  value: string;
  fallback?: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const dragRef = useRef<{
    pointerId: number;
    startX: number;
    startY: number;
    originX: number;
    originY: number;
  } | null>(null);

  const [cropOpen, setCropOpen] = useState(false);
  const [cropImage, setCropImage] = useState<HTMLImageElement | null>(null);
  const [zoom, setZoom] = useState(1);
  const [offset, setOffset] = useState<Point>({ x: 0, y: 0 });

  useEffect(() => {
    if (!cropOpen || !cropImage) {
      return;
    }
    const canvas = canvasRef.current;
    const context = canvas?.getContext("2d");
    if (!canvas || !context) {
      return;
    }
    context.clearRect(0, 0, CROP_SIZE, CROP_SIZE);
    context.fillStyle = "#ffffff";
    context.fillRect(0, 0, CROP_SIZE, CROP_SIZE);
    const rect = getImageRect(cropImage, zoom, offset);
    context.drawImage(cropImage, rect.x, rect.y, rect.width, rect.height);
  }, [cropOpen, cropImage, zoom, offset]);

  const closeCropper = useCallback(() => {
    setCropOpen(false);
    setCropImage(null);
    dragRef.current = null;
  }, []);

  useEffect(() => {
    if (!cropOpen) {
      return;
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        closeCropper();
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [closeCropper, cropOpen]);

  const handleFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) {
      return;
    }
    if (!file.type.startsWith("image/")) {
      Notification({ level: "warning", title: t("avatar.invalid"), message: file.name });
      return;
    }
    if (file.size > MAX_FILE_SIZE) {
      Notification({ level: "warning", title: t("avatar.tooLarge"), message: file.name });
      return;
    }
    const reader = new FileReader();
    reader.addEventListener("load", () => {
      const img = new Image();
      img.addEventListener("load", () => {
        setCropImage(img);
        setZoom(1);
        setOffset({ x: 0, y: 0 });
        setCropOpen(true);
      });
      img.addEventListener("error", () => {
        Notification({ level: "warning", title: t("avatar.loadFailed"), message: file.name });
      });
      img.src = String(reader.result);
    });
    reader.addEventListener("error", () => {
      Notification({ level: "warning", title: t("avatar.loadFailed"), message: file.name });
    });
    reader.readAsDataURL(file);
  };

  const handlePointerDown = (event: React.PointerEvent<HTMLCanvasElement>) => {
    if (!cropImage) {
      return;
    }
    event.currentTarget.setPointerCapture(event.pointerId);
    dragRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      originX: offset.x,
      originY: offset.y,
    };
  };

  const handlePointerMove = (event: React.PointerEvent<HTMLCanvasElement>) => {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== event.pointerId || !cropImage) {
      return;
    }
    const next = {
      x: drag.originX + (event.clientX - drag.startX),
      y: drag.originY + (event.clientY - drag.startY),
    };
    setOffset(clampOffset(cropImage, zoom, next));
  };

  const handlePointerEnd = (event: React.PointerEvent<HTMLCanvasElement>) => {
    if (dragRef.current?.pointerId === event.pointerId) {
      dragRef.current = null;
    }
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
  };

  const resetCrop = () => {
    setZoom(1);
    setOffset({ x: 0, y: 0 });
  };

  const zoomTo = (nextZoom: number) => {
    setZoom(nextZoom);
    if (cropImage) {
      setOffset(previous => clampOffset(cropImage, nextZoom, previous));
    }
  };

  const applyCrop = () => {
    if (!cropImage) {
      return;
    }
    const canvas = document.createElement("canvas");
    canvas.width = OUTPUT_SIZE;
    canvas.height = OUTPUT_SIZE;
    const context = canvas.getContext("2d");
    if (!context) {
      return;
    }
    const ratio = OUTPUT_SIZE / CROP_SIZE;
    const rect = getImageRect(cropImage, zoom, offset);
    context.fillStyle = "#ffffff";
    context.fillRect(0, 0, OUTPUT_SIZE, OUTPUT_SIZE);
    context.drawImage(
      cropImage,
      rect.x * ratio,
      rect.y * ratio,
      rect.width * ratio,
      rect.height * ratio,
    );
    onChange(canvas.toDataURL("image/jpeg", 0.85));
    closeCropper();
  };

  const initial = (fallback || "U").charAt(0).toUpperCase();

  return (
    <>
      <div className="flex items-start gap-4">
        <div className="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-lg border bg-muted">
          {value ? (
            <img src={value} alt="avatar" className="size-full object-cover" />
          ) : (
            <span className="text-lg font-medium text-muted-foreground">{initial}</span>
          )}
        </div>
        <div className="flex min-w-0 flex-col gap-1.5">
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => fileInputRef.current?.click()}
            >
              {t("avatar.upload")}
            </Button>
            {value && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => onChange("")}
              >
                {t("avatar.remove")}
              </Button>
            )}
          </div>
        </div>
      </div>
      <input
        ref={fileInputRef}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        className="hidden"
        onChange={handleFileChange}
      />

      {cropOpen && (
        <div
          className="fixed inset-0 z-60 flex items-center justify-center p-4"
          role="dialog"
          aria-modal="true"
          aria-label={t("avatar.cropTitle")}
          onClick={closeCropper}
        >
          <div
            className="w-full max-w-md rounded-xl bg-popover p-4 text-sm text-popover-foreground shadow-lg ring-1 ring-foreground/10"
            onClick={(event) => event.stopPropagation()}
          >
            <h2 className="mb-3 font-semibold">{t("avatar.cropTitle")}</h2>
            <div className="flex flex-col items-center gap-3">
              <canvas
                ref={canvasRef}
                width={CROP_SIZE}
                height={CROP_SIZE}
                className="size-80 cursor-grab touch-none rounded-lg border bg-muted active:cursor-grabbing"
                onPointerDown={handlePointerDown}
                onPointerMove={handlePointerMove}
                onPointerUp={handlePointerEnd}
                onPointerCancel={handlePointerEnd}
              />
              <p className="text-center text-xs text-muted-foreground">{t("avatar.cropHint")}</p>
              <div className="flex w-full items-center gap-3">
                <Label htmlFor="avatar-zoom" className="shrink-0 text-xs">{t("avatar.zoom")}</Label>
                <input
                  id="avatar-zoom"
                  type="range"
                  min={1}
                  max={3}
                  step={0.01}
                  value={zoom}
                  onChange={(event) => zoomTo(Number(event.target.value))}
                  className="w-full accent-primary"
                />
              </div>
            </div>
            <div className="mt-4 flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={closeCropper}>
                {t("common.cancel")}
              </Button>
              <Button type="button" variant="ghost" onClick={resetCrop}>
                {t("avatar.reset")}
              </Button>
              <Button type="button" onClick={applyCrop}>
                {t("avatar.apply")}
              </Button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
