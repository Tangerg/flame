import { Visitor } from "rolldown/utils";

// Parentheses and type assertions do not change the request that runs.
function expression(node) {
  while (
    node.type === "ParenthesizedExpression" ||
    (node.type.startsWith("TS") && node.expression)
  ) {
    node = node.expression;
  }
  return node;
}

export function visitModuleRequests(program, visit) {
  function request(node, kind) {
    const source = expression(node);
    if (source.type === "Literal" && typeof source.value === "string") {
      visit(source.value, kind);
    } else if (
      source.type === "TemplateLiteral" &&
      !source.expressions.length
    ) {
      visit(source.quasis[0].value.cooked, kind);
    } else {
      visit(undefined, kind);
    }
  }

  function declaration({ source }) {
    if (source) request(source, "import");
  }

  new Visitor({
    ImportDeclaration: declaration,
    ExportAllDeclaration: declaration,
    ExportNamedDeclaration: declaration,
    TSImportType: declaration,
    TSExternalModuleReference({ expression }) {
      request(expression, "import");
    },
    ImportExpression({ source }) {
      request(source, "dynamic imports");
    },
    CallExpression({ callee, arguments: args }) {
      const target = expression(callee);
      if (target.type !== "Identifier" || target.name !== "require") return;
      if (args.length === 1) {
        request(args[0], "require");
      } else {
        visit(undefined, "require");
      }
    },
  }).visit(program);
}

export function literalImports(program, filename) {
  const names = new Set();
  visitModuleRequests(program, (name, kind) => {
    if (name === undefined) {
      throw new Error(`${filename}: ${kind} must name a build-time module`);
    }
    names.add(name);
  });
  return names;
}
