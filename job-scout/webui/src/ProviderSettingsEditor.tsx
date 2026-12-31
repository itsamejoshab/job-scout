import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, RotateCcw, Save, Trash2 } from "lucide-react";
import { useId, useState, type ReactNode } from "react";

import {
  getDashboardStats,
  getProviderSettings,
  replaceProviderSettings,
  resetProviderSettings,
  type FantasticProviderOptions,
  type FantasticQuery,
  type IndeedProviderOptions,
  type ProviderSettings,
  type ProviderSettingsInput,
  type ZipRecruiterProviderOptions,
  type GlassdoorProviderOptions,
} from "./api";
import { CollapseToggle } from "./CollapseToggle";
import { Badge } from "./components/ui/badge";
import { Button } from "./components/ui/button";
import { cn } from "./lib/utils";
import { useDirtySection } from "./settingsDirty";

const linkedInWorkTypes = [
  { code: "1", label: "On-Site" },
  { code: "3", label: "Hybrid" },
  { code: "2", label: "Remote" },
] as const;

const indeedJobTypes = [
  "fulltime",
  "parttime",
  "contract",
  "internship",
  "temporary",
  "permanent",
  "seasonal",
  "freelance",
] as const;

const indeedFromDays = ["1", "3", "7", "14"] as const;
const indeedRadii = ["0", "5", "10", "15", "25", "35", "50", "100"] as const;
const zipRecruiterJobTypes = ["full_time", "part_time", "contract", "internship", "temporary"] as const;
const zipRecruiterPostedWithin = ["anytime", "today", "3days", "week", "2weeks", "month"] as const;
const zipRecruiterSorts = ["relevance", "date", "distance", "salary"] as const;
const zipRecruiterRadii = ["5", "10", "25", "50", "100"] as const;
const glassdoorRadii = ["0", "5", "10", "15", "25", "50", "100"] as const;
const glassdoorSorts = ["relevant_desc", "date_desc"] as const;
const fantasticWorkArrangements = ["On-site", "Hybrid", "Remote OK", "Remote Solely"] as const;
const fantasticEmploymentTypes = [
  "FULL_TIME",
  "PART_TIME",
  "CONTRACTOR",
  "TEMPORARY",
  "INTERN",
  "VOLUNTEER",
  "PER_DIEM",
  "OTHER",
] as const;
const fantasticMinLimit = 200;
const fantasticMaxLimit = 10000;

type LinkedInWorkType = (typeof linkedInWorkTypes)[number]["code"];

interface LinkedInLocation {
  location: string;
  workTypes: Record<LinkedInWorkType, boolean>;
}

interface LinkedInMatrix {
  queries: string[];
  locations: LinkedInLocation[];
}

interface DiceLocation {
  location: string;
  includeRemote: boolean;
}

interface DiceMatrix {
  queries: string[];
  locations: DiceLocation[];
}

interface IndeedLocation {
  location: string;
  radius: string;
  includeRemote: boolean;
  includeHybrid: boolean;
}

interface IndeedMatrix {
  queries: string[];
  locations: IndeedLocation[];
}

interface GlassdoorLocation {
  location: string;
  radius: string;
  includeRemote: boolean;
}

interface GlassdoorMatrix {
  queries: string[];
  locations: GlassdoorLocation[];
}

interface ProviderDraft extends ProviderSettingsInput {
  linkedInMatrix?: LinkedInMatrix;
  diceMatrix?: DiceMatrix;
  indeedMatrix?: IndeedMatrix;
  zipRecruiterMatrix?: IndeedMatrix;
  glassdoorMatrix?: GlassdoorMatrix;
  fantasticQueries?: FantasticQuery[];
}

const defaultIndeedRadius = "15";
const defaultZipRecruiterRadius = "25";
const defaultGlassdoorRadius = "25";

function defaultIndeedOptions(): IndeedProviderOptions {
  return {
    country: "us",
    jobType: "fulltime",
    fromDays: "1",
    maxRows: 100,
    enableUniqueJobs: true,
    includeSimilarJobs: false,
  };
}

function toIndeedOptions(raw: ProviderSettings["provider_options"]): IndeedProviderOptions {
  const defaults = defaultIndeedOptions();
  if (!raw || typeof raw !== "object") {
    return defaults;
  }
  const options = raw as Partial<IndeedProviderOptions>;
  return {
    country: typeof options.country === "string" && options.country ? options.country : defaults.country,
    jobType: typeof options.jobType === "string" && options.jobType ? options.jobType : defaults.jobType,
    fromDays: typeof options.fromDays === "string" && options.fromDays ? options.fromDays : defaults.fromDays,
    maxRows: typeof options.maxRows === "number" && options.maxRows > 0 ? options.maxRows : defaults.maxRows,
    enableUniqueJobs: typeof options.enableUniqueJobs === "boolean"
      ? options.enableUniqueJobs
      : defaults.enableUniqueJobs,
    includeSimilarJobs: typeof options.includeSimilarJobs === "boolean"
      ? options.includeSimilarJobs
      : defaults.includeSimilarJobs,
  };
}

function defaultZipRecruiterOptions(): ZipRecruiterProviderOptions {
  return {
    jobType: "full_time",
    postedWithin: "today",
    maxItems: 50,
    includeDetails: true,
    sort: "date",
  };
}

function defaultGlassdoorOptions(): GlassdoorProviderOptions {
  return {
    daysOld: 1,
    limit: 25,
    sortBy: "date_desc",
  };
}

function toGlassdoorOptions(raw: ProviderSettings["provider_options"]): GlassdoorProviderOptions {
  const defaults = defaultGlassdoorOptions();
  if (!raw || typeof raw !== "object") {
    return defaults;
  }
  const options = raw as Partial<GlassdoorProviderOptions>;
  return {
    daysOld: typeof options.daysOld === "number" && options.daysOld > 0 ? options.daysOld : defaults.daysOld,
    limit: typeof options.limit === "number" && options.limit > 0 ? options.limit : defaults.limit,
    sortBy: typeof options.sortBy === "string" && options.sortBy ? options.sortBy : defaults.sortBy,
  };
}

function toZipRecruiterOptions(raw: ProviderSettings["provider_options"]): ZipRecruiterProviderOptions {
  const defaults = defaultZipRecruiterOptions();
  if (!raw || typeof raw !== "object") {
    return defaults;
  }
  const options = raw as Partial<ZipRecruiterProviderOptions>;
  return {
    jobType: typeof options.jobType === "string" && options.jobType ? options.jobType : defaults.jobType,
    postedWithin: typeof options.postedWithin === "string" && options.postedWithin
      ? options.postedWithin
      : defaults.postedWithin,
    maxItems: typeof options.maxItems === "number" && options.maxItems > 0 ? options.maxItems : defaults.maxItems,
    includeDetails: typeof options.includeDetails === "boolean"
      ? options.includeDetails
      : defaults.includeDetails,
    sort: typeof options.sort === "string" && options.sort ? options.sort : defaults.sort,
  };
}

function legacyIndeedRadius(raw: ProviderSettings["provider_options"]): string {
  if (!raw || typeof raw !== "object") {
    return defaultIndeedRadius;
  }
  const radius = (raw as { radius?: unknown }).radius;
  return typeof radius === "string" && radius ? radius : defaultIndeedRadius;
}

function toLinkedInMatrix(searchQueries: ProviderSettings["search_queries"]): LinkedInMatrix {
  const queries: string[] = [];
  const locations = new Map<string, LinkedInLocation>();

  for (const query of searchQueries) {
    if (!queries.includes(query.keywords)) {
      queries.push(query.keywords);
    }
    let location = locations.get(query.location);
    if (!location) {
      location = {
        location: query.location,
        workTypes: { "1": false, "2": false, "3": false },
      };
      locations.set(query.location, location);
    }
    const codes = (query.f_WT ?? "")
      .split(/[,\s|]+/)
      .map((code) => code.trim())
      .filter(Boolean);
    if (codes.length === 0) {
      // No work-type selection means all three modes.
      location.workTypes = { "1": true, "2": true, "3": true };
      continue;
    }
    for (const code of codes) {
      if (code === "1" || code === "2" || code === "3") {
        location.workTypes[code] = true;
      }
    }
  }

  return { queries, locations: [...locations.values()] };
}

function fromLinkedInMatrix(matrix: LinkedInMatrix): ProviderSettings["search_queries"] {
  return matrix.queries.flatMap((keywords) =>
    matrix.locations.flatMap((location) => {
      const selected = linkedInWorkTypes
        .filter(({ code }) => location.workTypes[code])
        .map(({ code }) => code);
      if (selected.length === 0) {
        return [];
      }
      const f_WT = selected.length === linkedInWorkTypes.length ? "" : selected.join(",");
      return [{ keywords, location: location.location, f_WT }];
    }),
  );
}

function remoteFlag(value: ProviderSettings["search_queries"][number]["include_remote"]) {
  return value === true || value === "true";
}

function toDiceMatrix(searchQueries: ProviderSettings["search_queries"]): DiceMatrix {
  const queries: string[] = [];
  const locations: DiceLocation[] = [];
  const seen = new Map<string, number>();

  for (const query of searchQueries) {
    if (!queries.includes(query.keywords)) {
      queries.push(query.keywords);
    }
    const includeRemote = remoteFlag(query.include_remote);
    const key = `${query.location}\0${includeRemote ? "1" : "0"}`;
    const existing = seen.get(key);
    if (existing === undefined) {
      seen.set(key, locations.length);
      locations.push({ location: query.location, includeRemote });
      continue;
    }
    locations[existing] = { location: query.location, includeRemote };
  }

  return { queries, locations };
}

function fromDiceMatrix(matrix: DiceMatrix): ProviderSettingsInput["search_queries"] {
  const locations: DiceLocation[] = [];
  const seen = new Map<string, number>();
  for (const location of matrix.locations) {
    const city = location.location.trim();
    if (city === "") {
      locations.push(location);
      continue;
    }
    const key = `${city}\0${location.includeRemote ? "1" : "0"}`;
    const existing = seen.get(key);
    if (existing === undefined) {
      seen.set(key, locations.length);
      locations.push({ location: location.location, includeRemote: location.includeRemote });
      continue;
    }
    locations[existing] = { location: location.location, includeRemote: location.includeRemote };
  }
  return matrix.queries.flatMap((keywords) =>
    locations.map((location) => ({
      keywords,
      location: location.location,
      include_remote: location.includeRemote,
    })),
  );
}

function flagValue(value: ProviderSettings["search_queries"][number]["include_remote"]) {
  return value === true || value === "true";
}

function indeedLocationKey(location: string, includeRemote: boolean, includeHybrid: boolean) {
  return `${location}\0${includeRemote ? "1" : "0"}\0${includeHybrid ? "1" : "0"}`;
}

function toIndeedMatrix(
  searchQueries: ProviderSettings["search_queries"],
  fallbackRadius = defaultIndeedRadius,
): IndeedMatrix {
  const queries: string[] = [];
  const locations: IndeedLocation[] = [];
  const seen = new Map<string, number>();

  for (const query of searchQueries) {
    if (!queries.includes(query.keywords)) {
      queries.push(query.keywords);
    }
    const includeRemote = flagValue(query.include_remote);
    const includeHybrid = flagValue(query.include_hybrid);
    const radius = typeof query.radius === "string" && query.radius
      ? query.radius
      : fallbackRadius;
    const key = indeedLocationKey(query.location, includeRemote, includeHybrid);
    const existing = seen.get(key);
    if (existing === undefined) {
      seen.set(key, locations.length);
      locations.push({ location: query.location, radius, includeRemote, includeHybrid });
      continue;
    }
    locations[existing] = { location: query.location, radius, includeRemote, includeHybrid };
  }

  return { queries, locations };
}

function glassdoorLocationKey(location: string, includeRemote: boolean) {
  return `${location}\0${includeRemote ? "1" : "0"}`;
}

function toGlassdoorMatrix(
  searchQueries: ProviderSettings["search_queries"],
  fallbackRadius = defaultGlassdoorRadius,
): GlassdoorMatrix {
  const queries: string[] = [];
  const locations: GlassdoorLocation[] = [];
  const seen = new Map<string, number>();

  for (const query of searchQueries) {
    if (!queries.includes(query.keywords)) {
      queries.push(query.keywords);
    }
    const includeRemote = flagValue(query.include_remote);
    const radius = typeof query.radius === "string" && query.radius
      ? query.radius
      : fallbackRadius;
    const key = glassdoorLocationKey(query.location, includeRemote);
    const existing = seen.get(key);
    if (existing === undefined) {
      seen.set(key, locations.length);
      locations.push({ location: query.location, radius, includeRemote });
      continue;
    }
    locations[existing] = { location: query.location, radius, includeRemote };
  }

  return { queries, locations };
}

function fromGlassdoorMatrix(matrix: GlassdoorMatrix): ProviderSettingsInput["search_queries"] {
  const locations: GlassdoorLocation[] = [];
  const seen = new Map<string, number>();
  for (const location of matrix.locations) {
    const city = location.location.trim();
    if (city === "") {
      locations.push(location);
      continue;
    }
    const key = glassdoorLocationKey(city, location.includeRemote);
    const existing = seen.get(key);
    if (existing === undefined) {
      seen.set(key, locations.length);
      locations.push({
        location: location.location,
        radius: location.radius,
        includeRemote: location.includeRemote,
      });
      continue;
    }
    locations[existing] = {
      location: location.location,
      radius: location.radius,
      includeRemote: location.includeRemote,
    };
  }
  return matrix.queries.flatMap((keywords) =>
    locations.map((location) => ({
      keywords,
      location: location.location,
      radius: location.radius,
      include_remote: location.includeRemote,
    })),
  );
}

function fromIndeedMatrix(matrix: IndeedMatrix): ProviderSettingsInput["search_queries"] {
  const locations: IndeedLocation[] = [];
  const seen = new Map<string, number>();
  for (const location of matrix.locations) {
    const city = location.location.trim();
    if (city === "") {
      locations.push(location);
      continue;
    }
    const key = indeedLocationKey(city, location.includeRemote, location.includeHybrid);
    const existing = seen.get(key);
    if (existing === undefined) {
      seen.set(key, locations.length);
      locations.push({
        location: location.location,
        radius: location.radius,
        includeRemote: location.includeRemote,
        includeHybrid: location.includeHybrid,
      });
      continue;
    }
    locations[existing] = {
      location: location.location,
      radius: location.radius,
      includeRemote: location.includeRemote,
      includeHybrid: location.includeHybrid,
    };
  }
  return matrix.queries.flatMap((keywords) =>
    locations.map((location) => ({
      keywords,
      location: location.location,
      radius: location.radius,
      include_remote: location.includeRemote,
      include_hybrid: location.includeHybrid,
    })),
  );
}

function defaultFantasticQuery(): FantasticQuery {
  return {
    titleSearch: ["Desktop Support", "Application Support"],
    titleExclusionSearch: ["Manager", "Director"],
    locationSearch: ["United States"],
    locationExclusionSearch: ["India:*", "India"],
    aiWorkArrangementFilter: ["Remote Solely"],
    aiEmploymentTypeFilter: ["FULL_TIME"],
    limit: 200,
  };
}

function stringList(value: unknown): string[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const out: string[] = [];
  for (const item of value) {
    if (typeof item !== "string") {
      continue;
    }
    const word = item.trim();
    if (word !== "" && !out.includes(word)) {
      out.push(word);
    }
  }
  return out;
}

function toFantasticQueries(raw: ProviderSettings["provider_options"]): FantasticQuery[] {
  const fallback = [defaultFantasticQuery()];
  if (!raw || typeof raw !== "object") {
    return fallback;
  }
  const options = raw as Partial<FantasticProviderOptions>;
  if (!Array.isArray(options.queries) || options.queries.length === 0) {
    return fallback;
  }
  return options.queries.map((query) => {
    const limit = typeof query?.limit === "number" && query.limit >= fantasticMinLimit
      ? query.limit
      : 200;
    return {
      titleSearch: stringList(query?.titleSearch),
      titleExclusionSearch: stringList(query?.titleExclusionSearch),
      locationSearch: stringList(query?.locationSearch),
      locationExclusionSearch: stringList(query?.locationExclusionSearch),
      aiWorkArrangementFilter: stringList(query?.aiWorkArrangementFilter),
      aiEmploymentTypeFilter: stringList(query?.aiEmploymentTypeFilter),
      limit: Math.min(limit, fantasticMaxLimit),
    };
  });
}

function fromFantasticQueries(queries: FantasticQuery[]): ProviderSettingsInput["search_queries"] {
  return queries.map((query) => ({
    keywords: query.titleSearch.join(", "),
    location: query.locationSearch.join(", "),
  }));
}

function fantasticOptions(queries: FantasticQuery[]): FantasticProviderOptions {
  return { queries: queries.map((query) => ({ ...query })) };
}

function toInput(settings: ProviderSettings): ProviderDraft {
  const diceMatrix = settings.job_source === "DICE"
    ? toDiceMatrix(settings.search_queries)
    : undefined;
  const indeedMatrix = settings.job_source === "INDEED"
    ? toIndeedMatrix(settings.search_queries, legacyIndeedRadius(settings.provider_options))
    : undefined;
  const indeedOptions = settings.job_source === "INDEED"
    ? toIndeedOptions(settings.provider_options)
    : undefined;
  const zipRecruiterMatrix = settings.job_source === "ZIPRECRUITER"
    ? toIndeedMatrix(settings.search_queries, defaultZipRecruiterRadius)
    : undefined;
  const zipRecruiterOptions = settings.job_source === "ZIPRECRUITER"
    ? toZipRecruiterOptions(settings.provider_options)
    : undefined;
  const glassdoorMatrix = settings.job_source === "GLASSDOOR"
    ? toGlassdoorMatrix(settings.search_queries, defaultGlassdoorRadius)
    : undefined;
  const glassdoorOptions = settings.job_source === "GLASSDOOR"
    ? toGlassdoorOptions(settings.provider_options)
    : undefined;
  const fantasticQueries = settings.job_source === "FANTASTIC"
    ? toFantasticQueries(settings.provider_options)
    : undefined;
  return {
    enabled: settings.enabled,
    scrape_interval_seconds: settings.scrape_interval_seconds,
    timespan_code: settings.job_source === "INDEED" && indeedOptions
      ? indeedOptions.fromDays
      : settings.job_source === "ZIPRECRUITER" && zipRecruiterOptions
        ? zipRecruiterOptions.postedWithin
        : settings.job_source === "GLASSDOOR" && glassdoorOptions
          ? String(glassdoorOptions.daysOld)
          : settings.job_source === "FANTASTIC"
            ? "all"
            : settings.timespan_code,
    pages_to_scrape: settings.pages_to_scrape,
    rounds: settings.rounds,
    search_queries: settings.job_source === "DICE" && diceMatrix
      ? fromDiceMatrix(diceMatrix)
      : settings.job_source === "INDEED" && indeedMatrix
        ? fromIndeedMatrix(indeedMatrix)
        : settings.job_source === "ZIPRECRUITER" && zipRecruiterMatrix
          ? fromIndeedMatrix(zipRecruiterMatrix)
          : settings.job_source === "GLASSDOOR" && glassdoorMatrix
            ? fromGlassdoorMatrix(glassdoorMatrix)
            : settings.job_source === "FANTASTIC" && fantasticQueries
              ? fromFantasticQueries(fantasticQueries)
              : settings.search_queries.map((query) => ({
              keywords: query.keywords,
              location: query.location,
              f_WT: query.f_WT ?? "",
            })),
    global_searches: settings.job_source === "DICE" ||
      settings.job_source === "INDEED" ||
      settings.job_source === "ZIPRECRUITER" ||
      settings.job_source === "GLASSDOOR" ||
      settings.job_source === "FANTASTIC"
      ? []
      : [...settings.global_searches],
    provider_options: indeedOptions ?? zipRecruiterOptions ?? glassdoorOptions ??
      (fantasticQueries ? fantasticOptions(fantasticQueries) : undefined),
    linkedInMatrix: settings.job_source === "LINKEDIN"
      ? toLinkedInMatrix(settings.search_queries)
      : undefined,
    diceMatrix,
    indeedMatrix,
    zipRecruiterMatrix,
    glassdoorMatrix,
    fantasticQueries,
  };
}

function cloneInput(settings: ProviderDraft): ProviderSettingsInput {
  const body: ProviderSettingsInput = {
    enabled: settings.enabled,
    scrape_interval_seconds: settings.scrape_interval_seconds,
    timespan_code: settings.timespan_code,
    pages_to_scrape: settings.pages_to_scrape,
    rounds: settings.rounds,
    search_queries: settings.search_queries.map((query) => ({ ...query })),
    global_searches: [...settings.global_searches],
  };
  if (settings.provider_options) {
    body.provider_options = { ...settings.provider_options };
  }
  return body;
}

function inputsEqual(left: ProviderDraft, right: ProviderDraft) {
  return JSON.stringify(left) === JSON.stringify(right);
}

function SettingsGroup({
  title,
  hint,
  count,
  children,
}: {
  title: string;
  hint?: string;
  count?: string;
  children: ReactNode;
}) {
  return (
    <section className="border-b border-border/60 px-4 py-3 last:border-0">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <h4 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
          {title}
        </h4>
        {count && <span className="text-xs tabular-nums text-muted-foreground">{count}</span>}
      </div>
      {hint && <p className="mt-0.5 text-xs text-muted-foreground">{hint}</p>}
      {children}
    </section>
  );
}

function SettingRow({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <label className="settings-row">
      <span className="min-w-0">
        <span className="block text-sm font-medium">{label}</span>
        {hint && <span className="block text-xs text-muted-foreground">{hint}</span>}
      </span>
      {children}
    </label>
  );
}

function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <Button variant="danger" size="icon" className="h-9 w-9 shrink-0" aria-label={label} onClick={onClick}>
      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
    </Button>
  );
}

function LinkedInSearchEditor({
  matrix,
  onChange,
}: {
  matrix: LinkedInMatrix;
  onChange: (matrix: LinkedInMatrix) => void;
}) {
  return (
    <>
      <SettingsGroup
        title="Queries"
        hint="Combined with every location below."
        count={`${matrix.queries.length} queries`}
      >
        <div className="mt-2 max-w-md space-y-1.5">
          {matrix.queries.map((query, index) => (
            <div className="flex gap-2" key={index}>
              <input
                aria-label={`LinkedIn query ${index + 1}`}
                className="field-sm min-w-0 flex-1"
                value={query}
                onChange={(event) => {
                  const queries = matrix.queries.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item
                  );
                  onChange({ ...matrix, queries });
                }}
              />
              <RemoveButton
                label={`Remove LinkedIn query ${index + 1}`}
                onClick={() => onChange({
                  ...matrix,
                  queries: matrix.queries.filter((_, itemIndex) => itemIndex !== index),
                })}
              />
            </div>
          ))}
        </div>
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onChange({ ...matrix, queries: [...matrix.queries, ""] })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add LinkedIn query
        </Button>
      </SettingsGroup>

      <SettingsGroup
        title="Locations and work types"
        hint="LinkedIn geo ID. Selected work types are added to each query as natural-language text."
        count={`${matrix.locations.length} locations`}
      >
        {matrix.locations.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">
            No locations yet. Add a LinkedIn geo ID to start.
          </p>
        ) : (
          <table className="mt-2 max-w-md text-left text-sm">
            <thead>
              <tr className="text-xs font-medium text-muted-foreground">
                <th className="py-1 pr-3 font-medium">Geo ID</th>
                {linkedInWorkTypes.map(({ code, label }) => (
                  <th className="px-2 py-1 text-center font-medium" key={code}>{label}</th>
                ))}
                <th className="sr-only">Action</th>
              </tr>
            </thead>
            <tbody>
              {matrix.locations.map((location, index) => (
                <tr key={index}>
                  <td className="py-1 pr-3">
                    <input
                      type="number"
                      min={1}
                      step={1}
                      aria-label={`LinkedIn location ${index + 1}`}
                      className="field-sm w-32 tabular-nums"
                      value={location.location}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, location: event.target.value } : item
                        );
                        onChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  {linkedInWorkTypes.map(({ code, label }) => (
                    <td className="px-2 py-1 text-center" key={code}>
                      <input
                        type="checkbox"
                        aria-label={`LinkedIn location ${index + 1} ${label}`}
                        checked={location.workTypes[code]}
                        onChange={(event) => {
                          const locations = matrix.locations.map((item, itemIndex) =>
                            itemIndex === index
                              ? {
                                  ...item,
                                  workTypes: {
                                    ...item.workTypes,
                                    [code]: event.target.checked,
                                  },
                                }
                              : item
                          );
                          onChange({ ...matrix, locations });
                        }}
                      />
                    </td>
                  ))}
                  <td className="py-1 pl-2">
                    <RemoveButton
                      label={`Remove LinkedIn location ${index + 1}`}
                      onClick={() => onChange({
                        ...matrix,
                        locations: matrix.locations.filter((_, itemIndex) => itemIndex !== index),
                      })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onChange({
            ...matrix,
            locations: [
              ...matrix.locations,
              {
                location: "",
                workTypes: { "1": true, "2": false, "3": false },
              },
            ],
          })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add LinkedIn location
        </Button>
      </SettingsGroup>
    </>
  );
}

function DiceSearchEditor({
  matrix,
  onChange,
}: {
  matrix: DiceMatrix;
  onChange: (matrix: DiceMatrix) => void;
}) {
  return (
    <>
      <SettingsGroup
        title="Queries"
        hint="Combined with every location below."
        count={`${matrix.queries.length} queries`}
      >
        <div className="mt-2 max-w-md space-y-1.5">
          {matrix.queries.map((query, index) => (
            <div className="flex gap-2" key={index}>
              <input
                aria-label={`Dice query ${index + 1}`}
                className="field-sm min-w-0 flex-1"
                value={query}
                onChange={(event) => {
                  const queries = matrix.queries.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item
                  );
                  onChange({ ...matrix, queries });
                }}
              />
              <RemoveButton
                label={`Remove Dice query ${index + 1}`}
                onClick={() => onChange({
                  ...matrix,
                  queries: matrix.queries.filter((_, itemIndex) => itemIndex !== index),
                })}
              />
            </div>
          ))}
        </div>
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onChange({ ...matrix, queries: [...matrix.queries, ""] })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add Dice query
        </Button>
      </SettingsGroup>

      <SettingsGroup
        title="Locations"
        hint="Free-text city and state. Include remote is stored per location. Add the same city twice when you want both onsite and remote searches."
        count={`${matrix.locations.length} locations`}
      >
        {matrix.locations.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">
            No locations yet. Add a city and state to start.
          </p>
        ) : (
          <table className="mt-2 max-w-md text-left text-sm">
            <thead>
              <tr className="text-xs font-medium text-muted-foreground">
                <th className="py-1 pr-3 font-medium">Location</th>
                <th className="px-2 py-1 text-center font-medium">Include remote</th>
                <th className="sr-only">Action</th>
              </tr>
            </thead>
            <tbody>
              {matrix.locations.map((location, index) => (
                <tr key={index}>
                  <td className="py-1 pr-3">
                    <input
                      aria-label={`Dice location ${index + 1}`}
                      className="field-sm min-w-0 w-56"
                      value={location.location}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, location: event.target.value } : item
                        );
                        onChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="px-2 py-1 text-center">
                    <input
                      type="checkbox"
                      aria-label={`Dice location ${index + 1} include remote`}
                      checked={location.includeRemote}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index
                            ? { ...item, includeRemote: event.target.checked }
                            : item
                        );
                        onChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="py-1 pl-2">
                    <RemoveButton
                      label={`Remove Dice location ${index + 1}`}
                      onClick={() => onChange({
                        ...matrix,
                        locations: matrix.locations.filter((_, itemIndex) => itemIndex !== index),
                      })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onChange({
            ...matrix,
            locations: [
              ...matrix.locations,
              { location: "", includeRemote: true },
            ],
          })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add Dice location
        </Button>
      </SettingsGroup>
    </>
  );
}

function IndeedSearchEditor({
  matrix,
  options,
  onMatrixChange,
  onOptionsChange,
}: {
  matrix: IndeedMatrix;
  options: IndeedProviderOptions;
  onMatrixChange: (matrix: IndeedMatrix) => void;
  onOptionsChange: (options: IndeedProviderOptions) => void;
}) {
  return (
    <>
      <SettingsGroup
        title="Indeed run options"
        hint="Shared actor filters for every query and location pair."
      >
        <SettingRow label="Country" hint="Indeed country code, such as us.">
          <input
            aria-label="Indeed country"
            className="field-sm w-20 shrink-0"
            value={options.country}
            onChange={(event) => onOptionsChange({ ...options, country: event.target.value })}
          />
        </SettingRow>
        <SettingRow label="Job type">
          <select
            aria-label="Indeed job type"
            className="field-sm w-36 shrink-0"
            value={options.jobType}
            onChange={(event) => onOptionsChange({ ...options, jobType: event.target.value })}
          >
            {indeedJobTypes.map((jobType) => (
              <option key={jobType} value={jobType}>{jobType}</option>
            ))}
          </select>
        </SettingRow>
        <SettingRow label="From days" hint="Only jobs posted within this many days.">
          <select
            aria-label="Indeed from days"
            className="field-sm w-24 shrink-0"
            value={options.fromDays}
            onChange={(event) => onOptionsChange({ ...options, fromDays: event.target.value })}
          >
            {indeedFromDays.map((fromDays) => (
              <option key={fromDays} value={fromDays}>{fromDays}</option>
            ))}
          </select>
        </SettingRow>
        <SettingRow label="Max rows" hint="Maximum jobs to scrape per actor run.">
          <input
            type="number"
            min={1}
            max={1000}
            aria-label="Indeed max rows"
            className="field-sm w-24 shrink-0 tabular-nums"
            value={options.maxRows}
            onChange={(event) => onOptionsChange({
              ...options,
              maxRows: Number(event.target.value),
            })}
          />
        </SettingRow>
        <SettingRow label="Unique jobs" hint="Ask the actor to skip duplicate jobs.">
          <input
            type="checkbox"
            aria-label="Indeed enable unique jobs"
            checked={options.enableUniqueJobs}
            onChange={(event) => onOptionsChange({
              ...options,
              enableUniqueJobs: event.target.checked,
            })}
          />
        </SettingRow>
        <SettingRow label="Similar jobs" hint="Include Indeed similar-job results.">
          <input
            type="checkbox"
            aria-label="Indeed include similar jobs"
            checked={options.includeSimilarJobs}
            onChange={(event) => onOptionsChange({
              ...options,
              includeSimilarJobs: event.target.checked,
            })}
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup
        title="Queries"
        hint="Combined with every location below."
        count={`${matrix.queries.length} queries`}
      >
        <div className="mt-2 max-w-md space-y-1.5">
          {matrix.queries.map((query, index) => (
            <div className="flex gap-2" key={index}>
              <input
                aria-label={`Indeed query ${index + 1}`}
                className="field-sm min-w-0 flex-1"
                value={query}
                onChange={(event) => {
                  const queries = matrix.queries.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item
                  );
                  onMatrixChange({ ...matrix, queries });
                }}
              />
              <RemoveButton
                label={`Remove Indeed query ${index + 1}`}
                onClick={() => onMatrixChange({
                  ...matrix,
                  queries: matrix.queries.filter((_, itemIndex) => itemIndex !== index),
                })}
              />
            </div>
          ))}
        </div>
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onMatrixChange({ ...matrix, queries: [...matrix.queries, ""] })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add Indeed query
        </Button>
      </SettingsGroup>

      <SettingsGroup
        title="Locations"
        hint="Free-text city and state. Radius, remote, and hybrid are stored per location. Add the same city twice when you want both onsite and remote searches."
        count={`${matrix.locations.length} locations`}
      >
        {matrix.locations.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">
            No locations yet. Add a city and state to start.
          </p>
        ) : (
          <table className="mt-2 max-w-2xl text-left text-sm">
            <thead>
              <tr className="text-xs font-medium text-muted-foreground">
                <th className="py-1 pr-3 font-medium">Location</th>
                <th className="px-2 py-1 font-medium">Radius</th>
                <th className="px-2 py-1 text-center font-medium">Remote</th>
                <th className="px-2 py-1 text-center font-medium">Hybrid</th>
                <th className="sr-only">Action</th>
              </tr>
            </thead>
            <tbody>
              {matrix.locations.map((location, index) => (
                <tr key={index}>
                  <td className="py-1 pr-3">
                    <input
                      aria-label={`Indeed location ${index + 1}`}
                      className="field-sm min-w-0 w-56"
                      value={location.location}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, location: event.target.value } : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="px-2 py-1">
                    <select
                      aria-label={`Indeed location ${index + 1} radius`}
                      className="field-sm w-20"
                      value={location.radius}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, radius: event.target.value } : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    >
                      {indeedRadii.map((radius) => (
                        <option key={radius} value={radius}>{radius}</option>
                      ))}
                    </select>
                  </td>
                  <td className="px-2 py-1 text-center">
                    <input
                      type="checkbox"
                      aria-label={`Indeed location ${index + 1} remote`}
                      checked={location.includeRemote}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index
                            ? { ...item, includeRemote: event.target.checked }
                            : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="px-2 py-1 text-center">
                    <input
                      type="checkbox"
                      aria-label={`Indeed location ${index + 1} hybrid`}
                      checked={location.includeHybrid}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index
                            ? { ...item, includeHybrid: event.target.checked }
                            : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="py-1 pl-2">
                    <RemoveButton
                      label={`Remove Indeed location ${index + 1}`}
                      onClick={() => onMatrixChange({
                        ...matrix,
                        locations: matrix.locations.filter((_, itemIndex) => itemIndex !== index),
                      })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onMatrixChange({
            ...matrix,
            locations: [
              ...matrix.locations,
              {
                location: "",
                radius: defaultIndeedRadius,
                includeRemote: false,
                includeHybrid: false,
              },
            ],
          })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add Indeed location
        </Button>
      </SettingsGroup>
    </>
  );
}

function ZipRecruiterSearchEditor({
  matrix,
  options,
  onMatrixChange,
  onOptionsChange,
}: {
  matrix: IndeedMatrix;
  options: ZipRecruiterProviderOptions;
  onMatrixChange: (matrix: IndeedMatrix) => void;
  onOptionsChange: (options: ZipRecruiterProviderOptions) => void;
}) {
  return (
    <>
      <SettingsGroup
        title="ZipRecruiter run options"
        hint="Shared actor filters for every query and location pair."
      >
        <SettingRow label="Job type">
          <select
            aria-label="ZipRecruiter job type"
            className="field-sm w-36 shrink-0"
            value={options.jobType}
            onChange={(event) => onOptionsChange({ ...options, jobType: event.target.value })}
          >
            {zipRecruiterJobTypes.map((jobType) => (
              <option key={jobType} value={jobType}>{jobType}</option>
            ))}
          </select>
        </SettingRow>
        <SettingRow label="Posted within" hint="Only jobs posted in this window. Saved as the timespan code.">
          <select
            aria-label="ZipRecruiter posted within"
            className="field-sm w-28 shrink-0"
            value={options.postedWithin}
            onChange={(event) => onOptionsChange({ ...options, postedWithin: event.target.value })}
          >
            {zipRecruiterPostedWithin.map((postedWithin) => (
              <option key={postedWithin} value={postedWithin}>{postedWithin}</option>
            ))}
          </select>
        </SettingRow>
        <SettingRow label="Max items" hint="Maximum jobs to scrape per actor run.">
          <input
            type="number"
            min={1}
            max={5000}
            aria-label="ZipRecruiter max items"
            className="field-sm w-24 shrink-0 tabular-nums"
            value={options.maxItems}
            onChange={(event) => onOptionsChange({
              ...options,
              maxItems: Number(event.target.value),
            })}
          />
        </SettingRow>
        <SettingRow label="Include details" hint="Fetch full job descriptions. Job Scout filters on descriptions.">
          <input
            type="checkbox"
            aria-label="ZipRecruiter include details"
            checked={options.includeDetails}
            onChange={(event) => onOptionsChange({
              ...options,
              includeDetails: event.target.checked,
            })}
          />
        </SettingRow>
        <SettingRow label="Sort">
          <select
            aria-label="ZipRecruiter sort"
            className="field-sm w-28 shrink-0"
            value={options.sort}
            onChange={(event) => onOptionsChange({ ...options, sort: event.target.value })}
          >
            {zipRecruiterSorts.map((sort) => (
              <option key={sort} value={sort}>{sort}</option>
            ))}
          </select>
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup
        title="Queries"
        hint="Combined with every location below."
        count={`${matrix.queries.length} queries`}
      >
        <div className="mt-2 max-w-md space-y-1.5">
          {matrix.queries.map((query, index) => (
            <div className="flex gap-2" key={index}>
              <input
                aria-label={`ZipRecruiter query ${index + 1}`}
                className="field-sm min-w-0 flex-1"
                value={query}
                onChange={(event) => {
                  const queries = matrix.queries.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item
                  );
                  onMatrixChange({ ...matrix, queries });
                }}
              />
              <RemoveButton
                label={`Remove ZipRecruiter query ${index + 1}`}
                onClick={() => onMatrixChange({
                  ...matrix,
                  queries: matrix.queries.filter((_, itemIndex) => itemIndex !== index),
                })}
              />
            </div>
          ))}
        </div>
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onMatrixChange({ ...matrix, queries: [...matrix.queries, ""] })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add ZipRecruiter query
        </Button>
      </SettingsGroup>

      <SettingsGroup
        title="Locations"
        hint="Free-text city and state, or Remote. Radius, remote, and hybrid are stored per location. Add the same city twice when you want both onsite and remote searches."
        count={`${matrix.locations.length} locations`}
      >
        {matrix.locations.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">
            No locations yet. Add a city and state to start.
          </p>
        ) : (
          <table className="mt-2 max-w-2xl text-left text-sm">
            <thead>
              <tr className="text-xs font-medium text-muted-foreground">
                <th className="py-1 pr-3 font-medium">Location</th>
                <th className="px-2 py-1 font-medium">Radius</th>
                <th className="px-2 py-1 text-center font-medium">Remote</th>
                <th className="px-2 py-1 text-center font-medium">Hybrid</th>
                <th className="sr-only">Action</th>
              </tr>
            </thead>
            <tbody>
              {matrix.locations.map((location, index) => (
                <tr key={index}>
                  <td className="py-1 pr-3">
                    <input
                      aria-label={`ZipRecruiter location ${index + 1}`}
                      className="field-sm min-w-0 w-56"
                      value={location.location}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, location: event.target.value } : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="px-2 py-1">
                    <select
                      aria-label={`ZipRecruiter location ${index + 1} radius`}
                      className="field-sm w-20"
                      value={location.radius}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, radius: event.target.value } : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    >
                      {zipRecruiterRadii.map((radius) => (
                        <option key={radius} value={radius}>{radius}</option>
                      ))}
                    </select>
                  </td>
                  <td className="px-2 py-1 text-center">
                    <input
                      type="checkbox"
                      aria-label={`ZipRecruiter location ${index + 1} remote`}
                      checked={location.includeRemote}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index
                            ? { ...item, includeRemote: event.target.checked }
                            : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="px-2 py-1 text-center">
                    <input
                      type="checkbox"
                      aria-label={`ZipRecruiter location ${index + 1} hybrid`}
                      checked={location.includeHybrid}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index
                            ? { ...item, includeHybrid: event.target.checked }
                            : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="py-1 pl-2">
                    <RemoveButton
                      label={`Remove ZipRecruiter location ${index + 1}`}
                      onClick={() => onMatrixChange({
                        ...matrix,
                        locations: matrix.locations.filter((_, itemIndex) => itemIndex !== index),
                      })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onMatrixChange({
            ...matrix,
            locations: [
              ...matrix.locations,
              {
                location: "",
                radius: defaultZipRecruiterRadius,
                includeRemote: false,
                includeHybrid: false,
              },
            ],
          })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add ZipRecruiter location
        </Button>
      </SettingsGroup>
    </>
  );
}

function GlassdoorSearchEditor({
  matrix,
  options,
  onMatrixChange,
  onOptionsChange,
}: {
  matrix: GlassdoorMatrix;
  options: GlassdoorProviderOptions;
  onMatrixChange: (matrix: GlassdoorMatrix) => void;
  onOptionsChange: (options: GlassdoorProviderOptions) => void;
}) {
  return (
    <>
      <SettingsGroup
        title="Glassdoor run options"
        hint="Shared actor filters for every query and location pair."
      >
        <SettingRow label="Posted within" hint="Days old for the actor search, from 1 to 30. Saved as the timespan code.">
          <input
            type="number"
            min={1}
            max={30}
            aria-label="Glassdoor posted within"
            className="field-sm w-24 shrink-0 tabular-nums"
            value={options.daysOld}
            onChange={(event) => onOptionsChange({ ...options, daysOld: Number(event.target.value) })}
          />
        </SettingRow>
        <SettingRow label="Limit" hint="Maximum jobs to scrape per actor run.">
          <input
            type="number"
            min={1}
            max={1000}
            aria-label="Glassdoor limit"
            className="field-sm w-24 shrink-0 tabular-nums"
            value={options.limit}
            onChange={(event) => onOptionsChange({
              ...options,
              limit: Number(event.target.value),
            })}
          />
        </SettingRow>
        <SettingRow label="Sort">
          <select
            aria-label="Glassdoor sort"
            className="field-sm w-36 shrink-0"
            value={options.sortBy}
            onChange={(event) => onOptionsChange({ ...options, sortBy: event.target.value })}
          >
            {glassdoorSorts.map((sortBy) => (
              <option key={sortBy} value={sortBy}>{sortBy}</option>
            ))}
          </select>
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup
        title="Queries"
        hint="Combined with every location below. Glassdoor treats each keyword row as its own search."
        count={`${matrix.queries.length} queries`}
      >
        <div className="mt-2 max-w-md space-y-1.5">
          {matrix.queries.map((query, index) => (
            <div className="flex gap-2" key={index}>
              <input
                aria-label={`Glassdoor query ${index + 1}`}
                className="field-sm min-w-0 flex-1"
                value={query}
                onChange={(event) => {
                  const queries = matrix.queries.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item
                  );
                  onMatrixChange({ ...matrix, queries });
                }}
              />
              <RemoveButton
                label={`Remove Glassdoor query ${index + 1}`}
                onClick={() => onMatrixChange({
                  ...matrix,
                  queries: matrix.queries.filter((_, itemIndex) => itemIndex !== index),
                })}
              />
            </div>
          ))}
        </div>
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onMatrixChange({ ...matrix, queries: [...matrix.queries, ""] })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add Glassdoor query
        </Button>
      </SettingsGroup>

      <SettingsGroup
        title="Locations"
        hint="Use a city and state, or United States for a remote search. Remote searches send the actor remote filter. Radius 0 is exact location."
        count={`${matrix.locations.length} locations`}
      >
        {matrix.locations.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">
            No locations yet. Add a city and state to start.
          </p>
        ) : (
          <table className="mt-2 max-w-2xl text-left text-sm">
            <thead>
              <tr className="text-xs font-medium text-muted-foreground">
                <th className="py-1 pr-3 font-medium">Location</th>
                <th className="px-2 py-1 font-medium">Radius</th>
                <th className="px-2 py-1 text-center font-medium">Remote</th>
                <th className="sr-only">Action</th>
              </tr>
            </thead>
            <tbody>
              {matrix.locations.map((location, index) => (
                <tr key={index}>
                  <td className="py-1 pr-3">
                    <input
                      aria-label={`Glassdoor location ${index + 1}`}
                      className="field-sm min-w-0 w-56"
                      value={location.location}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, location: event.target.value } : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="px-2 py-1">
                    <select
                      aria-label={`Glassdoor location ${index + 1} radius`}
                      className="field-sm w-20"
                      value={location.radius}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, radius: event.target.value } : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    >
                      {glassdoorRadii.map((radius) => (
                        <option key={radius} value={radius}>{radius}</option>
                      ))}
                    </select>
                  </td>
                  <td className="px-2 py-1 text-center">
                    <input
                      type="checkbox"
                      aria-label={`Glassdoor location ${index + 1} remote`}
                      checked={location.includeRemote}
                      onChange={(event) => {
                        const locations = matrix.locations.map((item, itemIndex) =>
                          itemIndex === index
                            ? { ...item, includeRemote: event.target.checked }
                            : item
                        );
                        onMatrixChange({ ...matrix, locations });
                      }}
                    />
                  </td>
                  <td className="py-1 pl-2">
                    <RemoveButton
                      label={`Remove Glassdoor location ${index + 1}`}
                      onClick={() => onMatrixChange({
                        ...matrix,
                        locations: matrix.locations.filter((_, itemIndex) => itemIndex !== index),
                      })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <Button
          size="sm"
          variant="ghost"
          className="mt-2"
          onClick={() => onMatrixChange({
            ...matrix,
            locations: [
              ...matrix.locations,
              {
                location: "",
                radius: defaultGlassdoorRadius,
                includeRemote: false,
              },
            ],
          })}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add Glassdoor location
        </Button>
      </SettingsGroup>
    </>
  );
}

function StringListEditor({
  label,
  items,
  onChange,
}: {
  label: string;
  items: string[];
  onChange: (items: string[]) => void;
}) {
  return (
    <div className="mt-2 space-y-1.5">
      <p className="text-sm font-medium">{label}</p>
      {items.length === 0 ? (
        <p className="text-xs text-muted-foreground">No values yet.</p>
      ) : (
        items.map((item, index) => (
          <div className="flex gap-2" key={index}>
            <input
              aria-label={`${label} ${index + 1}`}
              className="field-sm min-w-0 flex-1"
              value={item}
              onChange={(event) => {
                onChange(items.map((value, itemIndex) =>
                  itemIndex === index ? event.target.value : value
                ));
              }}
            />
            <RemoveButton
              label={`Remove ${label} ${index + 1}`}
              onClick={() => onChange(items.filter((_, itemIndex) => itemIndex !== index))}
            />
          </div>
        ))
      )}
      <Button
        size="sm"
        variant="ghost"
        onClick={() => onChange([...items, ""])}
      >
        <Plus className="h-4 w-4" aria-hidden="true" />
        Add {label}
      </Button>
    </div>
  );
}

function toggleListValue(values: string[], value: string, checked: boolean) {
  if (checked) {
    return values.includes(value) ? values : [...values, value];
  }
  return values.filter((item) => item !== value);
}

function FantasticSearchEditor({
  queries,
  onChange,
}: {
  queries: FantasticQuery[];
  onChange: (queries: FantasticQuery[]) => void;
}) {
  const patchQuery = (index: number, next: FantasticQuery) => {
    onChange(queries.map((query, itemIndex) => itemIndex === index ? next : query));
  };
  return (
    <SettingsGroup
      title="Queries"
      hint="Each query is one actor run. Add a second query when you need a different title or location set."
      count={`${queries.length} queries`}
    >
      <div className="mt-2 space-y-4">
        {queries.map((query, index) => (
          <section className="rounded-md border border-border/60 p-3" key={index}>
            <div className="flex flex-wrap items-center gap-2">
              <h5 className="text-sm font-semibold">Query {index + 1}</h5>
              {queries.length > 1 && (
                <RemoveButton
                  label={`Remove Fantastic query ${index + 1}`}
                  onClick={() => onChange(queries.filter((_, itemIndex) => itemIndex !== index))}
                />
              )}
            </div>
            <StringListEditor
              label={`Fantastic query ${index + 1} title search`}
              items={query.titleSearch}
              onChange={(titleSearch) => patchQuery(index, { ...query, titleSearch })}
            />
            <StringListEditor
              label={`Fantastic query ${index + 1} title exclusion`}
              items={query.titleExclusionSearch}
              onChange={(titleExclusionSearch) => patchQuery(index, { ...query, titleExclusionSearch })}
            />
            <StringListEditor
              label={`Fantastic query ${index + 1} location search`}
              items={query.locationSearch}
              onChange={(locationSearch) => patchQuery(index, { ...query, locationSearch })}
            />
            <StringListEditor
              label={`Fantastic query ${index + 1} location exclusion`}
              items={query.locationExclusionSearch}
              onChange={(locationExclusionSearch) => patchQuery(index, { ...query, locationExclusionSearch })}
            />
            <fieldset className="mt-3">
              <legend className="text-sm font-medium">Work arrangement</legend>
              <p className="text-xs text-muted-foreground">
                Remote OK includes an office. Remote Solely has no office.
              </p>
              <div className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
                {fantasticWorkArrangements.map((value) => (
                  <label className="flex items-center gap-1.5 text-sm" key={value}>
                    <input
                      type="checkbox"
                      aria-label={`Fantastic query ${index + 1} work arrangement ${value}`}
                      checked={query.aiWorkArrangementFilter.includes(value)}
                      onChange={(event) => patchQuery(index, {
                        ...query,
                        aiWorkArrangementFilter: toggleListValue(
                          query.aiWorkArrangementFilter,
                          value,
                          event.target.checked,
                        ),
                      })}
                    />
                    {value}
                  </label>
                ))}
              </div>
            </fieldset>
            <fieldset className="mt-3">
              <legend className="text-sm font-medium">Employment type</legend>
              <div className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
                {fantasticEmploymentTypes.map((value) => (
                  <label className="flex items-center gap-1.5 text-sm" key={value}>
                    <input
                      type="checkbox"
                      aria-label={`Fantastic query ${index + 1} employment type ${value}`}
                      checked={query.aiEmploymentTypeFilter.includes(value)}
                      onChange={(event) => patchQuery(index, {
                        ...query,
                        aiEmploymentTypeFilter: toggleListValue(
                          query.aiEmploymentTypeFilter,
                          value,
                          event.target.checked,
                        ),
                      })}
                    />
                    {value}
                  </label>
                ))}
              </div>
            </fieldset>
            <SettingRow label="Limit" hint="Jobs to return for this query. Minimum 200, maximum 10,000.">
              <input
                type="number"
                min={fantasticMinLimit}
                max={fantasticMaxLimit}
                aria-label={`Fantastic query ${index + 1} limit`}
                className="field-sm w-24 shrink-0 tabular-nums"
                value={query.limit}
                onChange={(event) => patchQuery(index, {
                  ...query,
                  limit: Number(event.target.value),
                })}
              />
            </SettingRow>
          </section>
        ))}
      </div>
      <Button
        size="sm"
        variant="ghost"
        className="mt-2"
        onClick={() => onChange([...queries, defaultFantasticQuery()])}
      >
        <Plus className="h-4 w-4" aria-hidden="true" />
        Add Fantastic query
      </Button>
    </SettingsGroup>
  );
}

function GlobalSearchesEditor({
  source,
  searches,
  onChange,
}: {
  source: string;
  searches: string[];
  onChange: (searches: string[]) => void;
}) {
  return (
    <SettingsGroup
      title="Global searches"
      hint="Free-form search strings. Not combined with locations."
      count={`${searches.length} searches`}
    >
      {searches.length === 0 ? (
        <p className="mt-2 text-sm text-muted-foreground">No global searches.</p>
      ) : (
        <div className="mt-2 max-w-xl space-y-1.5">
          {searches.map((search, index) => (
            <div className="flex gap-2" key={index}>
              <input
                aria-label={`${source} global search ${index + 1}`}
                className="field-sm min-w-0 flex-1"
                value={search}
                onChange={(event) => {
                  const next = searches.map((item, itemIndex) =>
                    itemIndex === index ? event.target.value : item
                  );
                  onChange(next);
                }}
              />
              <RemoveButton
                label={`Remove ${source} global search ${index + 1}`}
                onClick={() => onChange(searches.filter((_, itemIndex) => itemIndex !== index))}
              />
            </div>
          ))}
        </div>
      )}
      <Button
        size="sm"
        variant="ghost"
        className="mt-2"
        onClick={() => onChange([...searches, ""])}
      >
        <Plus className="h-4 w-4" aria-hidden="true" />
        Add {source} global search
      </Button>
    </SettingsGroup>
  );
}

function ProviderSection({
  settings,
  implemented,
  configured,
  configurationMessage,
}: {
  settings: ProviderSettings;
  implemented: boolean;
  configured: boolean;
  configurationMessage?: string;
}) {
  const queryClient = useQueryClient();
  const initial = toInput(settings);
  const [base, setBase] = useState(initial);
  const [draft, setDraft] = useState(initial);
  const dirty = !inputsEqual(base, draft);
  const source = settings.job_source;
  const panelID = useId();
  const [open, setOpen] = useState(false);

  const acceptStored = (stored: ProviderSettings) => {
    const next = toInput(stored);
    setBase(next);
    setDraft(next);
    queryClient.setQueryData<Record<string, ProviderSettings>>(
      ["provider-settings"],
      (current) => ({ ...current, [source]: stored }),
    );
  };

  const save = useMutation({
    mutationFn: (next: ProviderSettingsInput) => replaceProviderSettings(source, next),
    onSuccess: acceptStored,
  });
  const reset = useMutation({
    mutationFn: () => resetProviderSettings(source),
    onSuccess: acceptStored,
  });
  const pending = save.isPending || reset.isPending;
  useDirtySection(
    source,
    dirty,
    source,
    () => save.mutate(cloneInput(draft)),
    pending,
  );

  const patch = (next: Partial<ProviderSettingsInput>) => {
    setDraft((current) => ({ ...current, ...next }));
  };
  const patchLinkedIn = (matrix: LinkedInMatrix) => {
    setDraft((current) => ({
      ...current,
      linkedInMatrix: matrix,
      search_queries: fromLinkedInMatrix(matrix),
    }));
  };
  const patchDice = (matrix: DiceMatrix) => {
    setDraft((current) => ({
      ...current,
      diceMatrix: matrix,
      search_queries: fromDiceMatrix(matrix),
      global_searches: [],
    }));
  };
  const patchIndeedMatrix = (matrix: IndeedMatrix) => {
    setDraft((current) => ({
      ...current,
      indeedMatrix: matrix,
      search_queries: fromIndeedMatrix(matrix),
      global_searches: [],
    }));
  };
  const patchIndeedOptions = (options: IndeedProviderOptions) => {
    setDraft((current) => ({
      ...current,
      provider_options: options,
      timespan_code: options.fromDays,
      global_searches: [],
    }));
  };
  const patchZipRecruiterMatrix = (matrix: IndeedMatrix) => {
    setDraft((current) => ({
      ...current,
      zipRecruiterMatrix: matrix,
      search_queries: fromIndeedMatrix(matrix),
      global_searches: [],
    }));
  };
  const patchZipRecruiterOptions = (options: ZipRecruiterProviderOptions) => {
    setDraft((current) => ({
      ...current,
      provider_options: options,
      timespan_code: options.postedWithin,
      global_searches: [],
    }));
  };
  const patchGlassdoorMatrix = (matrix: GlassdoorMatrix) => {
    setDraft((current) => ({
      ...current,
      glassdoorMatrix: matrix,
      search_queries: fromGlassdoorMatrix(matrix),
      global_searches: [],
    }));
  };
  const patchGlassdoorOptions = (options: GlassdoorProviderOptions) => {
    setDraft((current) => ({
      ...current,
      provider_options: options,
      timespan_code: String(options.daysOld),
      global_searches: [],
    }));
  };
  const patchFantastic = (queries: FantasticQuery[]) => {
    setDraft((current) => ({
      ...current,
      fantasticQueries: queries,
      search_queries: fromFantasticQueries(queries),
      provider_options: fantasticOptions(queries),
      timespan_code: "all",
      global_searches: [],
    }));
  };

  return (
    <article className="surface mt-3 overflow-hidden">
      <header
        className={cn(
          "flex flex-wrap items-center gap-x-3 gap-y-2 bg-muted/40 px-4 py-3",
          open && "border-b border-border/60",
        )}
      >
        <h3 className="min-w-0 flex-1 text-sm font-semibold tracking-tight">
          <CollapseToggle open={open} controls={panelID} onToggle={() => setOpen((value) => !value)}>
            {source} provider
          </CollapseToggle>
        </h3>
        {!implemented && <Badge variant="secondary">Not implemented</Badge>}
        {implemented && !configured && <Badge variant="secondary">Setup required</Badge>}
        {!open && (
          <span className="text-xs tabular-nums text-muted-foreground">
            {draft.enabled ? "Enabled" : "Disabled"} · {draft.search_queries.length}{" "}
            {draft.search_queries.length === 1 ? "query" : "queries"}
          </span>
        )}
        <div className="ml-auto flex items-center gap-2">
          {dirty && (
            <span className="text-xs font-medium text-accent-foreground">Unsaved changes</span>
          )}
          <Button
            size="sm"
            variant="ghost"
            disabled={pending}
            onClick={() => {
              if (window.confirm(`Reset ${source} settings to seed defaults?`)) {
                reset.mutate();
              }
            }}
          >
            <RotateCcw className="h-4 w-4" aria-hidden="true" />
            Reset {source} settings
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={!dirty || pending}
            onClick={() => save.mutate(cloneInput(draft))}
          >
            <Save className="h-4 w-4" aria-hidden="true" />
            Save {source} settings
          </Button>
        </div>
      </header>

      {open && (
        <div id={panelID}>
      {configurationMessage && (
        <p className="border-b border-border/60 bg-muted/20 px-4 py-3 text-sm text-muted-foreground">
          {configurationMessage}
        </p>
      )}

      <SettingsGroup title="Schedule">
        <SettingRow label="Enabled" hint="Include this provider in scheduled scrape runs.">
          <input
            type="checkbox"
            aria-label={`Enable ${source}`}
            checked={implemented && configured && draft.enabled}
            disabled={!implemented || !configured}
            onChange={(event) => patch({ enabled: event.target.checked })}
          />
        </SettingRow>
        <SettingRow label="Scrape interval" hint="Seconds to wait between scrape runs.">
          <input
            type="number"
            min={60}
            aria-label={`${source} scrape interval seconds`}
            className="field-sm w-24 shrink-0 tabular-nums"
            value={draft.scrape_interval_seconds}
            onChange={(event) => patch({ scrape_interval_seconds: Number(event.target.value) })}
          />
        </SettingRow>
        {source !== "INDEED" && source !== "ZIPRECRUITER" && source !== "GLASSDOOR" && source !== "FANTASTIC" && (
          <SettingRow label="Timespan code" hint="Provider code for posting age, such as r86400 for one day.">
            {source === "DICE" ? (
              <select
                aria-label="DICE posted date"
                className="field-sm w-28 shrink-0"
                value={draft.timespan_code}
                onChange={(event) => patch({ timespan_code: event.target.value })}
              >
                {["all", "24h", "3d", "7d", "30d"].map((code) => (
                  <option key={code} value={code}>{code}</option>
                ))}
              </select>
            ) : (
              <input
                aria-label={`${source} timespan code`}
                className="field-sm w-28 shrink-0"
                value={draft.timespan_code}
                onChange={(event) => patch({ timespan_code: event.target.value })}
              />
            )}
          </SettingRow>
        )}
        {source !== "INDEED" && source !== "FANTASTIC" && source !== "GLASSDOOR" && (
          <SettingRow
            label="Pages to scrape"
            hint={source === "ZIPRECRUITER"
              ? "Max result pages per actor run."
              : "Max result pages per search. Next start follows cards already returned; stops when a later page is shorter."}
          >
            <input
              type="number"
              min={1}
              aria-label={`${source} pages to scrape`}
              className="field-sm w-20 shrink-0 tabular-nums"
              value={draft.pages_to_scrape}
              onChange={(event) => patch({ pages_to_scrape: Number(event.target.value) })}
            />
          </SettingRow>
        )}
        <SettingRow label="Rounds" hint="Passes for each run, from 1 to 3.">
          <input
            type="number"
            min={1}
            max={3}
            aria-label={`${source} rounds`}
            className="field-sm w-20 shrink-0 tabular-nums"
            value={draft.rounds}
            onChange={(event) => patch({ rounds: Number(event.target.value) })}
          />
        </SettingRow>
      </SettingsGroup>

      {source === "LINKEDIN" && draft.linkedInMatrix ? (
        <LinkedInSearchEditor matrix={draft.linkedInMatrix} onChange={patchLinkedIn} />
      ) : source === "DICE" && draft.diceMatrix ? (
        <DiceSearchEditor matrix={draft.diceMatrix} onChange={patchDice} />
      ) : source === "INDEED" && draft.indeedMatrix ? (
        <IndeedSearchEditor
          matrix={draft.indeedMatrix}
          options={toIndeedOptions(draft.provider_options)}
          onMatrixChange={patchIndeedMatrix}
          onOptionsChange={patchIndeedOptions}
        />
      ) : source === "ZIPRECRUITER" && draft.zipRecruiterMatrix ? (
        <ZipRecruiterSearchEditor
          matrix={draft.zipRecruiterMatrix}
          options={toZipRecruiterOptions(draft.provider_options)}
          onMatrixChange={patchZipRecruiterMatrix}
          onOptionsChange={patchZipRecruiterOptions}
        />
      ) : source === "GLASSDOOR" && draft.glassdoorMatrix ? (
        <GlassdoorSearchEditor
          matrix={draft.glassdoorMatrix}
          options={toGlassdoorOptions(draft.provider_options)}
          onMatrixChange={patchGlassdoorMatrix}
          onOptionsChange={patchGlassdoorOptions}
        />
      ) : source === "FANTASTIC" && draft.fantasticQueries ? (
        <FantasticSearchEditor queries={draft.fantasticQueries} onChange={patchFantastic} />
      ) : (
        <SettingsGroup title="Search queries" count={`${draft.search_queries.length} queries`}>
          <table className="mt-2 max-w-xl text-left text-sm">
            <thead>
              <tr className="text-xs font-medium text-muted-foreground">
                <th className="py-1 pr-3 font-medium">Keywords</th>
                <th className="py-1 pr-3 font-medium">Location</th>
                <th className="sr-only">Action</th>
              </tr>
            </thead>
            <tbody>
              {draft.search_queries.map((query, index) => (
                <tr key={index}>
                  <td className="py-1 pr-3">
                    <input
                      aria-label={`${source} query keywords`}
                      className="field-sm w-40"
                      value={query.keywords}
                      onChange={(event) => {
                        const search_queries = draft.search_queries.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, keywords: event.target.value } : item
                        );
                        patch({ search_queries });
                      }}
                    />
                  </td>
                  <td className="py-1 pr-3">
                    <input
                      aria-label={`${source} query location`}
                      className="field-sm w-40"
                      value={query.location}
                      onChange={(event) => {
                        const search_queries = draft.search_queries.map((item, itemIndex) =>
                          itemIndex === index ? { ...item, location: event.target.value } : item
                        );
                        patch({ search_queries });
                      }}
                    />
                  </td>
                  <td className="py-1">
                    <RemoveButton
                      label={`Remove ${source} query ${index + 1}`}
                      onClick={() => patch({
                        search_queries: draft.search_queries.filter(
                          (_, itemIndex) => itemIndex !== index,
                        ),
                      })}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <Button
            size="sm"
            variant="ghost"
            className="mt-2"
            onClick={() => patch({
              search_queries: [
                ...draft.search_queries,
                { keywords: "", location: "" },
              ],
            })}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            Add {source} query
          </Button>
        </SettingsGroup>
      )}

      {source !== "DICE" && source !== "INDEED" && source !== "ZIPRECRUITER" && source !== "GLASSDOOR" && source !== "FANTASTIC" && (
        <GlobalSearchesEditor
          source={source}
          searches={draft.global_searches}
          onChange={(global_searches) => patch({ global_searches })}
        />
      )}

      <SettingsGroup title="State">
        <div className="mt-1 space-y-0.5 text-xs text-muted-foreground">
          <p>Last scraped: {formatTimestamp(settings.last_scraped_at)}</p>
          <p>Next eligible: {formatTimestamp(settings.next_eligible_at)}</p>
          <p>Identifier: {settings.id}</p>
          <p>Updated: {formatTimestamp(settings.updated_at)}</p>
        </div>
      </SettingsGroup>

      {(save.isError || reset.isError) && (
        <p className="border-t border-border/60 px-4 py-3 text-sm text-destructive">
          {(save.error ?? reset.error)?.message}
        </p>
      )}
        </div>
      )}
    </article>
  );
}

function formatTimestamp(value: string | null) {
  if (!value) {
    return "never";
  }
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString();
}

export function ProviderSettingsEditor() {
  const providers = useQuery({
    queryKey: ["provider-settings"],
    queryFn: getProviderSettings,
  });
  const dashboard = useQuery({
    queryKey: ["dashboard-stats"],
    queryFn: getDashboardStats,
  });
  const implemented = new Map(
    dashboard.data?.providers.map((provider) => [provider.job_source, provider.implemented]) ?? [],
  );
  const configured = new Map(
    dashboard.data?.providers.map((provider) => [provider.job_source, provider.configured ?? true]) ?? [],
  );
  const configurationMessages = new Map(
    dashboard.data?.providers.map((provider) => [
      provider.job_source,
      provider.configuration_message,
    ]) ?? [],
  );

  if (providers.isPending) {
    return <p className="mt-2 text-sm text-muted-foreground">Loading provider settings.</p>;
  }
  if (providers.isError || !providers.data) {
    return <p className="mt-2 text-sm text-destructive">Provider settings are unavailable.</p>;
  }

  return (
    <>
      {Object.values(providers.data)
        .sort((left, right) => left.job_source.localeCompare(right.job_source))
        .map((settings) => (
          <ProviderSection
            key={settings.job_source}
            settings={settings}
            implemented={implemented.get(settings.job_source) ?? false}
            configured={configured.get(settings.job_source) ?? true}
            configurationMessage={configurationMessages.get(settings.job_source)}
          />
        ))}
    </>
  );
}
