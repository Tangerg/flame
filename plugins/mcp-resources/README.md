# MCP resources

MCP servers can offer resources to read, such as files, records and pages of
documentation. `flame.mcp-resources` gives the agent two tools for them.

`mcp_list_resources` lists what every enabled server offers, or one of them. A
server decides how many entries it returns at a time. The answer then holds a
cursor, and the agent asks that server again with it. Templates, which stand for
many resources, come after the last entry. A server that cannot answer is listed
with the reason, and one that offers nothing is left out.

`mcp_read_resource` reads one resource by its URI. Text arrives as it is. Pictures
and other files appear in the session, and the model sees those of a kind that it
accepts.

Both tools ask for approval like those of any other plugin. What you decide on the
[Tools page](../tools/README.md) about the tools of a server does not cover its
resources. Add servers in the [MCP settings](../mcp/README.md).

A resource that wants input from the user first cannot be read. Only a tool of the
server can ask for it.
