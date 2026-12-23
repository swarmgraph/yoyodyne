#!/usr/bin/env node
// Holds the bar a factory's page draws through the one dashboard
// (assets/machine-bar.js) to its words: it is drawn only under
// /factories/<name>/, names the factory and its build, carries the one
// dashboard's menu with this page marked in words, and says in words when the
// menu could not be read. TestTheMachineBarHoldsUnderNode runs it.
//
// Usage: node machine-bar.test.js

"use strict";

const assert = require("assert");
const path = require("path");

const bar = require(path.join(__dirname, "..", "assets", "machine-bar.js"));

assert.strictEqual(bar.shown("/factories/shop/"), true);
assert.strictEqual(bar.shown("/factories/shop/documents/brief"), true);
assert.strictEqual(bar.shown("/"), false, "on its own address the page draws no bar");
assert.strictEqual(bar.shown("/backlog"), false);
assert.strictEqual(bar.factoryOf("/factories/shop/backlog"), "shop");

const view = {
  this_page: "shop: Working",
  menu: [
    { label: "All factories", says: "All factories", href: "/" },
    { label: "shop: Working", says: "shop: Working (this page)", href: "/factories/shop/", current: true },
    { label: "blog: Stuck", says: "blog: Stuck", href: "/factories/blog/" }
  ]
};
const said = bar.words(view, "shop", "v0.8.0-771");
assert.deepStrictEqual(said.entries.map((entry) => entry.says), ["All factories", "shop: Working (this page)", "blog: Stuck"]);
assert.deepStrictEqual(said.entries.map((entry) => entry.current), [false, true, false]);
assert.strictEqual(said.thisPage, "This page: shop: Working");
assert.strictEqual(said.build, "shop's page, drawn by its build v0.8.0-771");
assert.strictEqual(bar.words({}, "shop", "").build, "shop's page; its build is not known");
assert.strictEqual(bar.failed("the one dashboard answered 401"), "The menu of factories could not be read: the one dashboard answered 401");

console.log("machine-bar: ok");
