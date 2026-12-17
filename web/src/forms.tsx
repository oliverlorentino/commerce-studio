import React from "react";
export function Input({
  label,
  name,
  value = "",
  number = false,
  required = false,
}: {
  label: string;
  name: string;
  value?: string | number;
  number?: boolean;
  required?: boolean;
}) {
  return (
    <label>
      {label}
      <input
        type={number ? "number" : "text"}
        name={name}
        defaultValue={value}
        min={0}
        step={number ? "0.01" : undefined}
        required={required}
        maxLength={500}
      />
    </label>
  );
}
export function values(e: React.FormEvent<HTMLFormElement>) {
  e.preventDefault();
  const data = new FormData(e.currentTarget);
  return (k: string) => String(data.get(k) || "").trim();
}
