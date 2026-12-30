import { useState } from "react";

import { useQuery } from "@tanstack/react-query";

import { testMatch } from "@api/generated/endpoints/match/match";
import type { TitleAlias } from "@api/generated/model";
import { useLibraries } from "@api/kodi";
import { useAliases, useCreateAlias } from "@api/library";
import { listRequests } from "@api/requests";
import { Button } from "@components/ui/Button";
import { Input } from "@components/ui/Field";
import { aliasKind, titleWithYear } from "@features/library/labels";

const key = (phrase: string) => phrase.trim().toLowerCase().replace(/\s+/g, " ");

export function MissedTitles({ libraryId }: { libraryId: number }) {
  const libs = useLibraries();
  const aliases = useAliases(libraryId);
  const log = useQuery({
    queryFn: ({ signal }) => listRequests({ echo: true, limit: 50, outcome: "not_found" }, { signal }),
    queryKey: ["missed-titles", libraryId],
    refetchOnWindowFocus: true,
  });
  const members = libs.data?.find((lib) => lib.id === libraryId)?.members;
  const unique = new Map<string, string>();
  for (const r of log.data?.items ?? []) {
    if (
      r.simulated ||
      !members?.some((m) => m.name === r.target) ||
      !/^(PlayMedia|WatchMovie|ShuffleShow|BingeShow|WatchShow|WatchEpisode)$/.test(r.intent)
    )
      continue;
    const phrase = key(r.heard);
    if (phrase && !unique.has(phrase) && !aliases.data?.some((a) => key(a.alias) === phrase))
      unique.set(phrase, r.heard.trim());
  }
  return (
    <section className="flex flex-col gap-2 border-line-soft border-t pt-4" aria-label="Missed titles">
      <div className="flex items-center justify-between">
        <h3 className="font-sans font-semibold">Missed titles</h3>
        <Button
          variant="ghost"
          pending={log.isFetching}
          onClick={() => {
            void log.refetch();
            void aliases.refetch();
          }}
        >
          Refresh
        </Button>
      </div>
      <p className="text-muted text-[13px]">
        Recent Echo requests for this library. Choose a suggestion to save the phrase locally.
      </p>
      {log.isError || libs.isError || aliases.isError ? (
        <p role="alert">Couldn’t load missed titles. Try refreshing.</p>
      ) : log.isPending || libs.isPending || aliases.isPending ? (
        <p>Checking requests…</p>
      ) : !unique.size ? (
        <p className="text-sm">No recent misses to review.</p>
      ) : (
        Array.from(unique.values()).map((heard) => <Suggestions key={heard} heard={heard} libraryId={libraryId} />)
      )}
    </section>
  );
}

function Suggestions({ heard, libraryId }: { heard: string; libraryId: number }) {
  const save = useCreateAlias();
  const result = useQuery({
    queryFn: ({ signal }) => testMatch({ kinds: ["movie", "tvshow"], library_id: libraryId, query: heard }, { signal }),
    queryKey: ["suggestions", libraryId, heard],
    staleTime: 30000,
  });
  const items = result.data?.candidates.filter((c) => c.media_id > 0).slice(0, 3) ?? [];
  return (
    <div className="rounded-lg bg-neutral-bg p-3">
      <p className="mb-2 break-words font-medium">“{heard}”</p>
      <div className="flex flex-wrap gap-2">
        {result.isPending
          ? "Looking for matches…"
          : result.isError
            ? "Couldn’t check suggestions."
            : !items.length
              ? "No suggestions. Try a different spelling above."
              : items.map((c, i) => {
                  const kind = aliasKind(c.kind);
                  if (!kind) return null;
                  const title = titleWithYear(c);
                  return (
                    <Button
                      key={kind + c.media_id}
                      disabled={save.isPending || heard.length > 140}
                      onClick={() => save.mutate({ alias: heard, kind, library_id: libraryId, media_id: c.media_id })}
                    >
                      {i === 0 && result.data?.decision === "play" ? "Save current match" : "Save"} · {title} (
                      {kind === "movie" ? "Film" : "TV"})
                    </Button>
                  );
                })}
      </div>
    </div>
  );
}

export function EditAlias({ alias }: { alias: TitleAlias }) {
  const [value, setValue] = useState<string | null>(null);
  const save = useCreateAlias();
  const kind = aliasKind(alias.kind);
  if (!kind) return null;
  if (value === null)
    return (
      <button
        type="button"
        className="px-2 py-1 underline"
        aria-label={`Edit ${alias.alias}`}
        onClick={() => setValue(alias.alias)}
      >
        Edit
      </button>
    );
  return (
    <form
      className="flex flex-wrap gap-1"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(
          { alias: value.trim(), kind, library_id: alias.library_id, media_id: alias.media_id, replace_id: alias.id },
          { onSuccess: () => setValue(null) },
        );
      }}
    >
      <Input aria-label="Spoken phrase" maxLength={140} value={value} onChange={(e) => setValue(e.target.value)} />
      <Button type="submit" pending={save.isPending} disabled={!value.trim() || value.trim() === alias.alias}>
        Save
      </Button>
      <Button type="button" variant="ghost" onClick={() => setValue(null)}>
        Cancel
      </Button>
    </form>
  );
}
