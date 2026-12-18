"use client";

import { Bar, CartesianGrid, ComposedChart, Legend, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

type Point = { day: string; views: number; paid_orders: number };

function shortDay(iso: string): string {
  const [, m, d] = iso.split("-");
  return `${Number(d)}/${Number(m)}`;
}

// Views as bars on the left axis, paid orders as a line on the right: the
// two differ by two orders of magnitude, so one axis would flatten orders.
export function SalesPageStatsChart({ series }: { series: Point[] }) {
  return (
    <div className="h-72 w-full">
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={series} margin={{ top: 8, right: 8, left: -12, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--color-neutral-200)" />
          <XAxis dataKey="day" tickFormatter={shortDay} tick={{ fontSize: 11 }} interval="preserveStartEnd" minTickGap={16} />
          <YAxis yAxisId="v" allowDecimals={false} tick={{ fontSize: 11 }} />
          <YAxis yAxisId="o" orientation="right" allowDecimals={false} tick={{ fontSize: 11 }} />
          <Tooltip
            labelFormatter={(l) => shortDay(String(l))}
            formatter={(value, name) => [Number(value).toLocaleString("id-ID"), name === "views" ? "Kunjungan" : "Pesanan terbayar"]}
          />
          <Legend formatter={(v) => (v === "views" ? "Kunjungan" : "Pesanan terbayar")} wrapperStyle={{ fontSize: 12 }} />
          <Bar yAxisId="v" dataKey="views" fill="var(--color-brand-300)" radius={[3, 3, 0, 0]} />
          <Line yAxisId="o" dataKey="paid_orders" stroke="var(--color-brand-800)" strokeWidth={2} dot={false} type="monotone" />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  );
}
