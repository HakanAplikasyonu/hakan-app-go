"use client";

import {
  Maximize2,
  Paperclip,
  RotateCcw,
  SendHorizonal,
  Sparkles,
  Upload,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState, type DragEvent } from "react";

import { Button } from "@/components/ui/button";
import { Hint } from "@/components/ui/hint";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import type { AsistanChat } from "../hooks/use-asistan-chat";
import { ACCEPT_ATTRIBUTE } from "../lib/asistan";
import type { AsistanMessage } from "../services/asistan.service";
import { AnswerCard, FileCardView, UploadRow } from "./asistan-cards";

function hasFiles(e: DragEvent) {
  return Array.from(e.dataTransfer?.types ?? []).includes("Files");
}

/**
 * The chat itself (#1167): the drawer and the full-screen page both show
 * it. Files are dropped, pasted or picked anywhere on it; Enter sends.
 */
export function AsistanPanel({
  chat,
  contextLabel,
  expandHref,
  titleId,
  className,
}: {
  chat: AsistanChat;
  contextLabel: string;
  /** "Tam ekran aç" (the drawer only). */
  expandHref?: string;
  titleId?: string;
  className?: string;
}) {
  const { t } = useLocale();
  const [text, setText] = useState("");
  const [dragging, setDragging] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const depth = useRef(0);

  const count = chat.entries.length;
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [count, chat.streaming?.text]);

  const submit = (value = text) => {
    if (!value.trim() || chat.streaming) return;
    void chat.send(value);
    setText("");
  };

  const takeFiles = (files: FileList | File[] | null | undefined) => {
    const list = Array.from(files ?? []);
    if (!list.length) return;
    void chat.uploadFiles(list);
    // Not the attach button: its hint would stay open over the input.
    input.current?.focus();
  };

  const empty = chat.loaded && count === 0 && !chat.streaming;

  return (
    <div
      className={cn("relative flex min-h-0 flex-1 flex-col", className)}
      onDragEnter={(e) => {
        if (!hasFiles(e)) return;
        e.preventDefault();
        depth.current++;
        setDragging(true);
      }}
      onDragOver={(e) => {
        if (hasFiles(e)) e.preventDefault();
      }}
      onDragLeave={() => {
        depth.current = Math.max(0, depth.current - 1);
        if (depth.current === 0) setDragging(false);
      }}
      onDrop={(e) => {
        if (!hasFiles(e)) return;
        e.preventDefault();
        depth.current = 0;
        setDragging(false);
        takeFiles(e.dataTransfer.files);
      }}
    >
      <header className="flex items-start gap-3 border-b px-4 py-3 pe-12">
        <span className="bg-brand text-on-brand grid size-9 shrink-0 place-items-center rounded-full">
          <Sparkles className="size-4" aria-hidden />
        </span>
        <div className="min-w-0 flex-1">
          <h2 id={titleId} className="text-base leading-tight font-semibold">
            {t("office.asistan.title")}
          </h2>
          <p className="text-muted-foreground truncate text-xs">
            {contextLabel}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {count > 0 ? (
            <Hint label={t("office.asistan.new_chat")}>
              <Button
                size="icon-sm"
                variant="ghost"
                onClick={() => void chat.reset()}
                aria-label={t("office.asistan.new_chat")}
              >
                <RotateCcw aria-hidden />
              </Button>
            </Hint>
          ) : null}
          {expandHref ? (
            <Hint label={t("office.asistan.expand")}>
              <Button size="icon-sm" variant="ghost" asChild>
                <Link href={expandHref} aria-label={t("office.asistan.expand")}>
                  <Maximize2 aria-hidden />
                </Link>
              </Button>
            </Hint>
          ) : null}
        </div>
      </header>

      <div
        role="log"
        aria-live="polite"
        aria-relevant="additions"
        aria-label={t("office.asistan.log_label")}
        className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-4"
        data-testid="asistan-log"
      >
        {empty ? (
          <EmptyState
            starters={chat.starters}
            onPick={() => fileInput.current?.click()}
            onAsk={(q) => submit(q)}
          />
        ) : null}
        {chat.entries.map((e) =>
          e.type === "upload" ? (
            <UploadRow key={e.upload.id} upload={e.upload} />
          ) : (
            <MessageView
              key={e.message.uuid}
              message={e.message}
              onSend={submit}
              chat={chat}
            />
          ),
        )}
        {chat.streaming ? (
          <div className="max-w-[90%] text-sm" aria-busy="true">
            {chat.streaming.text ? (
              <p className="whitespace-pre-wrap">{chat.streaming.text}</p>
            ) : (
              <p className="text-muted-foreground flex items-center gap-2">
                <span
                  className="bg-brand size-2 animate-pulse rounded-full"
                  aria-hidden
                />
                {chat.streaming.status || t("office.asistan.thinking")}
              </p>
            )}
          </div>
        ) : null}
        <div ref={end} />
      </div>

      {chat.progress ? (
        <p
          className="text-muted-foreground border-t px-4 py-1.5 text-xs"
          aria-live="polite"
        >
          {t("office.asistan.progress", {
            done: chat.progress.done,
            total: chat.progress.total,
          })}
        </p>
      ) : null}
      {chat.error ? (
        <p
          role="alert"
          className="bg-danger-tint text-danger border-t px-4 py-2 text-sm"
        >
          {chat.error}
        </p>
      ) : null}

      <form
        className="border-t p-3"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <div className="bg-background focus-within:ring-ring/50 flex items-end gap-1.5 rounded-lg border p-1.5 focus-within:ring-[3px]">
          <Hint label={t("office.asistan.attach")}>
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              onClick={() => fileInput.current?.click()}
              aria-label={t("office.asistan.attach")}
            >
              <Paperclip aria-hidden />
            </Button>
          </Hint>
          <input
            ref={fileInput}
            type="file"
            multiple
            accept={ACCEPT_ATTRIBUTE}
            className="sr-only"
            tabIndex={-1}
            aria-hidden
            data-testid="asistan-file-input"
            onChange={(e) => {
              takeFiles(e.target.files);
              e.target.value = "";
            }}
          />
          <Textarea
            ref={input}
            value={text}
            rows={1}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (
                e.key === "Enter" &&
                !e.shiftKey &&
                !e.nativeEvent.isComposing
              ) {
                e.preventDefault();
                submit();
              }
            }}
            onPaste={(e) => {
              const files = Array.from(e.clipboardData.files);
              if (files.length) {
                e.preventDefault();
                takeFiles(files);
              }
            }}
            placeholder={t("office.asistan.placeholder")}
            aria-label={t("office.asistan.input_label")}
            className="max-h-40 min-h-9 flex-1 resize-none border-0 bg-transparent px-1.5 py-2 shadow-none focus-visible:ring-0 dark:bg-transparent"
          />
          <Button
            type="submit"
            size="icon-sm"
            className="bg-brand text-on-brand hover:bg-brand/90"
            disabled={!text.trim() || !!chat.streaming}
            aria-label={t("office.asistan.send")}
          >
            <SendHorizonal aria-hidden />
          </Button>
        </div>
        <p className="text-muted-foreground mt-1.5 px-1 text-[11px] max-md:hidden">
          {t("office.asistan.keyboard_hint")}
          {chat.loaded && !chat.ai
            ? ` · ${t("office.asistan.rules_note")}`
            : ""}
        </p>
      </form>

      {dragging ? (
        <div
          className="bg-background/85 border-brand pointer-events-none absolute inset-2 z-10 grid place-items-center rounded-xl border-2 border-dashed backdrop-blur-sm"
          aria-hidden
        >
          <p className="text-brand-text flex items-center gap-2 text-base font-semibold">
            <Upload className="size-5" />
            {t("office.asistan.drop_here")}
          </p>
        </div>
      ) : null}
    </div>
  );
}

function EmptyState({
  starters,
  onPick,
  onAsk,
}: {
  starters: string[];
  onPick: () => void;
  onAsk: (q: string) => void;
}) {
  const { t } = useLocale();
  return (
    <div className="flex flex-col gap-4 py-2">
      <Button
        type="button"
        variant="ghost"
        onClick={onPick}
        className="hover:border-brand hover:bg-brand-tint/40 focus-visible:ring-ring/50 flex h-auto w-full flex-col items-center gap-2 rounded-xl border-2 border-dashed px-4 py-8 text-center whitespace-normal transition-colors focus-visible:ring-[3px] focus-visible:outline-none"
      >
        <Upload className="text-brand-text size-6" aria-hidden />
        <span className="text-sm font-semibold">
          {t("office.asistan.empty_title")}
        </span>
        <span className="text-muted-foreground max-w-sm text-xs leading-relaxed">
          {t("office.asistan.empty_body")}
        </span>
      </Button>
      {starters.length ? (
        <div>
          <p className="text-muted-foreground mb-1.5 text-xs font-medium">
            {t("office.asistan.suggestions")}
          </p>
          <div className="flex flex-wrap gap-1.5">
            {starters.map((s) => (
              <Button
                key={s}
                size="sm"
                variant="outline"
                className="h-auto py-1.5 whitespace-normal"
                onClick={() => onAsk(s)}
              >
                {s}
              </Button>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}

function MessageView({
  message,
  onSend,
  chat,
}: {
  message: AsistanMessage;
  onSend: (text: string) => void;
  chat: AsistanChat;
}) {
  if (message.role === "file" && message.file)
    return (
      <FileCardView
        card={message.file}
        onResolve={(body) => chat.resolve(message.uuid, body)}
      />
    );
  if (message.role === "user")
    return (
      <div className="flex justify-end">
        <p className="bg-brand-tint text-foreground max-w-[85%] rounded-2xl rounded-br-md px-3.5 py-2 text-sm whitespace-pre-wrap">
          {message.text}
        </p>
      </div>
    );
  return (
    <div className="space-y-2" data-testid="asistan-answer">
      <p className="text-sm whitespace-pre-wrap">{message.text}</p>
      {message.cards.map((c, i) => (
        <AnswerCard
          key={i}
          card={c}
          onSend={onSend}
          onDecide={(action, confirm) =>
            chat.decide(message.uuid, action, confirm)
          }
        />
      ))}
      {message.suggestions.length ? (
        <div className="flex flex-wrap gap-1.5">
          {message.suggestions.map((s) => (
            <Button
              key={s}
              size="sm"
              variant="ghost"
              className="text-brand-text h-auto py-1 whitespace-normal"
              onClick={() => onSend(s)}
            >
              {s}
            </Button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
